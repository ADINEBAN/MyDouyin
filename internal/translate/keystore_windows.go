//go:build windows

package translate

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	windowsCredTargetOpenAI = "MyDouyin/OpenAI/APIKey"
	windowsCredUserName     = "MyDouyin"
	errNotFoundWin32        = syscall.Errno(1168) // ERROR_NOT_FOUND
)

var (
	advapi32       = windows.NewLazySystemDLL("advapi32.dll")
	procCredReadW  = advapi32.NewProc("CredReadW")
	procCredWriteW = advapi32.NewProc("CredWriteW")
	procCredDelete = advapi32.NewProc("CredDeleteW")
	procCredFree   = advapi32.NewProc("CredFree")
)

type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

type windowsCredentialStore struct {
	target string
}

// DefaultKeyStore returns the native OS credential store:
// Windows Credential Manager on Windows, macOS Keychain on macOS,
// and securestore sealed file on Linux.
func DefaultKeyStore() KeyStore {
	return windowsCredentialStore{target: windowsCredTargetOpenAI}
}

func (s windowsCredentialStore) BackendName() string {
	return "Windows Credential Manager"
}

func (s windowsCredentialStore) Load() (string, error) {
	targetPtr, err := windows.UTF16PtrFromString(s.target)
	if err != nil {
		return "", err
	}
	var cred *winCredential
	r1, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&cred)),
	)
	if r1 == 0 {
		if errors.Is(callErr, errNotFoundWin32) {
			return "", nil
		}
		return "", fmt.Errorf("windows credential manager read: %w", callErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	if cred == nil || cred.CredentialBlob == nil || cred.CredentialBlobSize == 0 {
		return "", nil
	}
	blob := unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)
	return strings.TrimSpace(string(blob)), nil
}

func (s windowsCredentialStore) Save(secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return s.Delete()
	}
	targetPtr, err := windows.UTF16PtrFromString(s.target)
	if err != nil {
		return err
	}
	userPtr, err := windows.UTF16PtrFromString(windowsCredUserName)
	if err != nil {
		return err
	}
	data := []byte(secret)
	cred := winCredential{
		Type:               credTypeGeneric,
		TargetName:         targetPtr,
		CredentialBlobSize: uint32(len(data)),
		CredentialBlob:     &data[0],
		Persist:            credPersistLocalMachine,
		UserName:           userPtr,
	}
	r1, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	clear(data)
	if r1 == 0 {
		return fmt.Errorf("windows credential manager write: %w", callErr)
	}
	return nil
}

func (s windowsCredentialStore) Delete() error {
	targetPtr, err := windows.UTF16PtrFromString(s.target)
	if err != nil {
		return err
	}
	r1, _, callErr := procCredDelete.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(credTypeGeneric),
		0,
	)
	if r1 == 0 && !errors.Is(callErr, errNotFoundWin32) {
		return fmt.Errorf("windows credential manager delete: %w", callErr)
	}
	return nil
}

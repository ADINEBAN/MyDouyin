//go:build darwin && !ios

package translate

import (
	"fmt"
	"runtime"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	macKeychainService = "dev.margbug.mydouyin"
	macKeychainAccount = "openai-api-key"
	errSecItemNotFound = -25300
	utf8Encoding       = 0x08000100
	genericPassword    = 0x67656e70
	attrService        = 0x73766365
	attrAccount        = 0x61636374
	attrLabel          = 7
)

type macKeychainAttr struct {
	tag, length uint32
	data        *byte
}

type macKeychainAttrs struct {
	count uint32
	attr  *macKeychainAttr
}

type macKeychainAPI struct {
	find        func(keychain uintptr, serviceLen uint32, service string, accountLen uint32, account string, n *uint32, data *unsafe.Pointer, item *uintptr) int32
	freeContent func(attrs uintptr, data unsafe.Pointer) int32
	create      func(class uint32, attrs *macKeychainAttrs, n uint32, data *byte, keychain, access uintptr, item *uintptr) int32
	modify      func(item uintptr, attrs uintptr, n uint32, data *byte) int32
	deleteItem  func(item uintptr) int32
	cfRelease   func(ref uintptr)
}

func loadMacKeychain() (*macKeychainAPI, error) {
	sec, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		return nil, err
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		return nil, err
	}
	var k macKeychainAPI
	for _, f := range []struct {
		fn   any
		lib  uintptr
		name string
	}{
		{&k.find, sec, "SecKeychainFindGenericPassword"},
		{&k.freeContent, sec, "SecKeychainItemFreeContent"},
		{&k.create, sec, "SecKeychainItemCreateFromContent"},
		{&k.modify, sec, "SecKeychainItemModifyContent"},
		{&k.deleteItem, sec, "SecKeychainItemDelete"},
		{&k.cfRelease, cf, "CFRelease"},
	} {
		sym, err := purego.Dlsym(f.lib, f.name)
		if err != nil {
			return nil, err
		}
		purego.RegisterFunc(f.fn, sym)
	}
	return &k, nil
}

type darwinKeychainStore struct {
	service string
	account string
}

// DefaultKeyStore returns the macOS Keychain credential store on macOS.
func DefaultKeyStore() KeyStore {
	return darwinKeychainStore{service: macKeychainService, account: macKeychainAccount}
}

func (s darwinKeychainStore) BackendName() string {
	return "macOS Keychain"
}

func (s darwinKeychainStore) Load() (string, error) {
	k, err := loadMacKeychain()
	if err != nil {
		return "", err
	}
	var n uint32
	var data unsafe.Pointer
	st := k.find(0, uint32(len(s.service)), s.service, uint32(len(s.account)), s.account, &n, &data, nil)
	if st == errSecItemNotFound {
		return "", nil
	}
	if st != 0 {
		return "", fmt.Errorf("macOS Keychain read failed (OSStatus %d)", st)
	}
	defer k.freeContent(0, data)
	return strings.TrimSpace(string(unsafe.Slice((*byte)(data), n))), nil
}

func (s darwinKeychainStore) Save(secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return s.Delete()
	}
	k, err := loadMacKeychain()
	if err != nil {
		return err
	}
	raw := []byte(secret)
	defer clear(raw)
	var item uintptr
	st := k.find(0, uint32(len(s.service)), s.service, uint32(len(s.account)), s.account, nil, nil, &item)
	if st == 0 && item != 0 {
		defer k.cfRelease(item)
		if mod := k.modify(item, 0, uint32(len(raw)), &raw[0]); mod != 0 {
			return fmt.Errorf("macOS Keychain update failed (OSStatus %d)", mod)
		}
		return nil
	}
	label := "MyDouyin OpenAI API Key"
	attr := []macKeychainAttr{
		{attrService, uint32(len(s.service)), unsafe.StringData(s.service)},
		{attrAccount, uint32(len(s.account)), unsafe.StringData(s.account)},
		{attrLabel, uint32(len(label)), unsafe.StringData(label)},
	}
	attrs := &macKeychainAttrs{uint32(len(attr)), &attr[0]}
	if cr := k.create(genericPassword, attrs, uint32(len(raw)), &raw[0], 0, 0, nil); cr != 0 {
		return fmt.Errorf("macOS Keychain save failed (OSStatus %d)", cr)
	}
	runtime.KeepAlive(attr)
	return nil
}

func (s darwinKeychainStore) Delete() error {
	k, err := loadMacKeychain()
	if err != nil {
		return err
	}
	var item uintptr
	st := k.find(0, uint32(len(s.service)), s.service, uint32(len(s.account)), s.account, nil, nil, &item)
	if st == errSecItemNotFound || item == 0 {
		return nil
	}
	if st != 0 {
		return fmt.Errorf("macOS Keychain lookup failed (OSStatus %d)", st)
	}
	defer k.cfRelease(item)
	if del := k.deleteItem(item); del != 0 {
		return fmt.Errorf("macOS Keychain delete failed (OSStatus %d)", del)
	}
	return nil
}

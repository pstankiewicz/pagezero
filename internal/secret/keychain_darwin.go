//go:build darwin && cgo

package secret

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>
#include <string.h>

// pz_query builds the generic-password query for a service and an account.
static CFMutableDictionaryRef pz_query(const char *svc, const char *acct) {
	CFMutableDictionaryRef q = CFDictionaryCreateMutable(NULL, 0,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	if (q == NULL) {
		return NULL;
	}
	CFStringRef s = CFStringCreateWithCString(NULL, svc, kCFStringEncodingUTF8);
	CFStringRef a = CFStringCreateWithCString(NULL, acct, kCFStringEncodingUTF8);
	if (s == NULL || a == NULL) {
		if (s != NULL) CFRelease(s);
		if (a != NULL) CFRelease(a);
		CFRelease(q);
		return NULL;
	}
	CFDictionarySetValue(q, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(q, kSecAttrService, s);
	CFDictionarySetValue(q, kSecAttrAccount, a);
	CFRelease(s);
	CFRelease(a);
	return q;
}

// pz_set stores or replaces the password. It returns an OSStatus (0 is ok);
// -1 means out of memory.
static int pz_set(const char *svc, const char *acct, const char *pw, int n) {
	CFMutableDictionaryRef q = pz_query(svc, acct);
	if (q == NULL) return -1;
	CFDataRef data = CFDataCreate(NULL, (const UInt8 *)pw, n);
	if (data == NULL) {
		CFRelease(q);
		return -1;
	}
	CFMutableDictionaryRef attrs = CFDictionaryCreateMutable(NULL, 0,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	if (attrs == NULL) {
		CFRelease(data);
		CFRelease(q);
		return -1;
	}
	CFDictionarySetValue(attrs, kSecValueData, data);
	OSStatus st = SecItemUpdate(q, attrs);
	if (st == errSecItemNotFound) {
		CFDictionarySetValue(q, kSecValueData, data);
		st = SecItemAdd(q, NULL);
	}
	CFRelease(attrs);
	CFRelease(data);
	CFRelease(q);
	return (int)st;
}

// pz_get copies the password into buf (at most cap bytes) and sets *n. It
// returns an OSStatus; -2 means the password does not fit.
static int pz_get(const char *svc, const char *acct, char *buf, int cap, int *n) {
	CFMutableDictionaryRef q = pz_query(svc, acct);
	if (q == NULL) return -1;
	CFDictionarySetValue(q, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(q, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef res = NULL;
	OSStatus st = SecItemCopyMatching(q, &res);
	CFRelease(q);
	if (st != errSecSuccess) {
		return (int)st;
	}
	int rc = 0;
	if (res == NULL || CFGetTypeID(res) != CFDataGetTypeID()) {
		rc = -1;
	} else {
		CFIndex len = CFDataGetLength((CFDataRef)res);
		if (len > cap) {
			rc = -2;
		} else {
			memcpy(buf, CFDataGetBytePtr((CFDataRef)res), (size_t)len);
			*n = (int)len;
		}
	}
	if (res != NULL) CFRelease(res);
	return rc;
}

static int pz_delete(const char *svc, const char *acct) {
	CFMutableDictionaryRef q = pz_query(svc, acct);
	if (q == NULL) return -1;
	OSStatus st = SecItemDelete(q);
	CFRelease(q);
	return (int)st;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// errSecItemNotFound is the OSStatus of a missing item.
const errSecItemNotFound = -25300

// osStore is the macOS Keychain (generic passwords of the login keychain).
type osStore struct{}

func statusErr(op string, st C.int) error {
	// Only the status code: never the secret or the names.
	return fmt.Errorf("secret: keychain %s failed (status %d)", op, int(st))
}

func (osStore) Get(service, account string) (string, error) {
	if err := checkName(service); err != nil {
		return "", err
	}
	if err := checkName(account); err != nil {
		return "", err
	}
	cs, ca := C.CString(service), C.CString(account)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(ca))
	buf := make([]byte, MaxLen)
	var n C.int
	st := C.pz_get(cs, ca, (*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)), &n)
	switch {
	case st == errSecItemNotFound:
		return "", ErrNotFound
	case st == -2:
		return "", ErrInvalid
	case st != 0:
		return "", statusErr("read", st)
	}
	v := string(buf[:n])
	if err := checkSecret(v); err != nil {
		return "", err
	}
	return v, nil
}

func (osStore) Set(service, account, secret string) error {
	if err := checkName(service); err != nil {
		return err
	}
	if err := checkName(account); err != nil {
		return err
	}
	if err := checkSecret(secret); err != nil {
		return err
	}
	cs, ca := C.CString(service), C.CString(account)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(ca))
	pw := []byte(secret)
	if st := C.pz_set(cs, ca, (*C.char)(unsafe.Pointer(&pw[0])), C.int(len(pw))); st != 0 {
		return statusErr("write", st)
	}
	return nil
}

func (osStore) Delete(service, account string) error {
	if err := checkName(service); err != nil {
		return err
	}
	if err := checkName(account); err != nil {
		return err
	}
	cs, ca := C.CString(service), C.CString(account)
	defer C.free(unsafe.Pointer(cs))
	defer C.free(unsafe.Pointer(ca))
	if st := C.pz_delete(cs, ca); st != 0 && st != errSecItemNotFound {
		return statusErr("delete", st)
	}
	return nil
}

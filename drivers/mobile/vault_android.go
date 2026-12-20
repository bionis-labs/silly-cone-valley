//go:build android

package mobile

// #include "vaultjni_android.h"
import "C"

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"unsafe"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var (
	errNoActivity = errors.New("The app window is not ready yet.")
	errNoReply    = errors.New("The phone's key vault did not answer.")
	errBadKey     = errors.New("The phone's key vault gave a key the app does not understand.")
	errBadWindow  = errors.New("The phone's key vault gave a lock window the app does not understand.")
)

var (
	javaLock  sync.RWMutex
	javaReady = make(chan struct{})
	javaOnce  sync.Once
)

//export Java_com_wails_app_KeyVault_nativeInit
func Java_com_wails_app_KeyVault_nativeInit(env *C.JNIEnv, _ C.jclass, vault C.jobject) {
	javaLock.Lock()
	C.vaultSet(env, vault)
	javaLock.Unlock()
	javaOnce.Do(func() { close(javaReady) })
}

func awaitJava(ctx context.Context) error {
	select {
	case <-javaReady:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func callJava(name string, args ...string) (string, error) {
	var strings [3]*C.char
	for i, arg := range args {
		strings[i] = C.CString(arg)
	}
	cname := C.CString(name)
	javaLock.RLock()
	reply := C.vaultCall(cname, strings[0], strings[1], strings[2])
	javaLock.RUnlock()
	C.free(unsafe.Pointer(cname))
	for _, text := range strings {
		if text != nil {
			C.free(unsafe.Pointer(text))
		}
	}
	if reply == nil {
		return "", errNoReply
	}
	defer C.free(unsafe.Pointer(reply))
	return C.GoString(reply), nil
}

func askJava(ctx context.Context, name string, args ...string) (string, error) {
	if err := awaitJava(ctx); err != nil {
		return "", err
	}
	text, err := callJava(name, args...)
	if err != nil {
		return "", err
	}
	return decodeReply(text)
}

func encoded(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }

type AndroidVault struct{}

var _ Vault = AndroidVault{}

func NewAndroidVault() AndroidVault { return AndroidVault{} }

func AndroidFilesDir(ctx context.Context) (string, error) { return askJava(ctx, "filesDir") }

func (AndroidVault) PublicKeyLine(ctx context.Context) (string, error) {
	value, err := askJava(ctx, "publicKey")
	if err != nil {
		return "", err
	}
	der, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return "", errBadKey
	}
	return pairingLineFromSPKI(der)
}

func (AndroidVault) Sign(ctx context.Context, data []byte) ([]byte, error) {
	if err := awaitJava(ctx); err != nil {
		return nil, err
	}
	text, err := callJava("sign", base64.StdEncoding.EncodeToString(data))
	if err != nil {
		return nil, err
	}
	return decodeSignature(text)
}

func (AndroidVault) LockWindow(ctx context.Context) (domain.LockWindow, error) {
	value, err := askJava(ctx, "lockWindow", strconv.Itoa(domain.DefaultLockWindow.Seconds()))
	if err != nil {
		return 0, err
	}
	seconds, err := strconv.Atoi(value)
	if err != nil {
		return 0, errBadWindow
	}
	return domain.ParseLockWindow(seconds)
}

func (AndroidVault) SetLockWindow(ctx context.Context, window domain.LockWindow) error {
	_, err := askJava(ctx, "setLockWindow", strconv.Itoa(window.Seconds()))
	return err
}

func (AndroidVault) Reset(ctx context.Context) error {
	_, err := askJava(ctx, "reset")
	return err
}

type AndroidNavigator struct{}

func callReady(name string, args ...string) error {
	select {
	case <-javaReady:
	default:
		return errNoActivity
	}
	text, err := callJava(name, args...)
	if err != nil {
		return err
	}
	_, err = decodeReply(text)
	return err
}

func (AndroidNavigator) Remotes(choices []RemoteChoice, current string) error {
	list, err := json.Marshal(choices)
	if err != nil {
		return err
	}
	return callReady("setRemotes", encoded(string(list)), encoded(current))
}

func (AndroidNavigator) Reconnecting(name string) error {
	return callReady("reconnecting", encoded(name))
}

func (AndroidNavigator) Reconnected() error {
	return callReady("reconnected")
}

var _ Navigator = AndroidNavigator{}

func (AndroidNavigator) Navigate(url string, bridges bool) error {
	flag := "0"
	if bridges {
		flag = "1"
	}
	return callReady("navigate", encoded(url), flag)
}

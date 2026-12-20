//go:build android

package mobile

// #include "vaultjni_android.h"
import "C"

import (
	"context"
	"encoding/base64"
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
)

var (
	javaLock  sync.RWMutex
	javaReady = make(chan struct{})
	javaOnce  sync.Once
	prompts   promptRegistry
)

//export Java_com_wails_app_KeyVault_nativeInit
func Java_com_wails_app_KeyVault_nativeInit(env *C.JNIEnv, _ C.jclass, vault C.jobject) {
	javaLock.Lock()
	C.vaultSet(env, vault)
	javaLock.Unlock()
	javaOnce.Do(func() { close(javaReady) })
}

//export Java_com_wails_app_KeyVault_nativeResult
func Java_com_wails_app_KeyVault_nativeResult(env *C.JNIEnv, _ C.jclass, id C.jstring, json C.jstring) {
	idText := C.vaultText(env, id)
	jsonText := C.vaultText(env, json)
	defer C.free(unsafe.Pointer(idText))
	defer C.free(unsafe.Pointer(jsonText))
	if idText == nil || jsonText == nil {
		return
	}
	prompts.complete(C.GoString(idText), C.GoString(jsonText))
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
	value, err := askJava(ctx, "publicKey", strconv.Itoa(domain.DefaultKeyWindow.Seconds()))
	if err != nil {
		return "", err
	}
	der, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return "", errBadKey
	}
	return pairingLineFromSPKI(der)
}

func (AndroidVault) Sign(ctx context.Context, data []byte, reason string) ([]byte, error) {
	id, results := prompts.open()
	defer prompts.close(id)
	if _, err := askJava(ctx, "signWithPrompt", id, base64.StdEncoding.EncodeToString(data), encoded(reason)); err != nil {
		return nil, err
	}
	select {
	case result := <-results:
		return result.der, result.err
	case <-ctx.Done():
		_, _ = callJava("cancelPrompt", id)
		return nil, context.Cause(ctx)
	}
}

func (AndroidVault) Invalidated(ctx context.Context) bool {
	value, err := askJava(ctx, "isInvalidated")
	return err == nil && value == "true"
}

func (AndroidVault) Window(ctx context.Context) (domain.KeyWindow, error) {
	value, err := askJava(ctx, "keyWindow", strconv.Itoa(domain.DefaultKeyWindow.Seconds()))
	if err != nil {
		return 0, err
	}
	seconds, err := strconv.Atoi(value)
	if err != nil {
		return 0, errBadKey
	}
	return domain.ParseKeyWindow(seconds)
}

func (AndroidVault) Reset(ctx context.Context, window domain.KeyWindow) error {
	_, err := askJava(ctx, "reset", strconv.Itoa(window.Seconds()))
	return err
}

type AndroidNavigator struct{}

var _ Navigator = AndroidNavigator{}

func (AndroidNavigator) Navigate(url string, bridges bool) error {
	select {
	case <-javaReady:
	default:
		return errNoActivity
	}
	flag := "0"
	if bridges {
		flag = "1"
	}
	text, err := callJava("navigate", encoded(url), flag)
	if err != nil {
		return err
	}
	_, err = decodeReply(text)
	return err
}

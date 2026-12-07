//go:build !android && (amd64 || arm64) && !guigo_gtk3

package guigo

import (
	"context"
	"fmt"
	"reflect"

	"github.com/ebitengine/purego"
)

func loadCUPS() error {
	cupsOnce.Do(func() {
		handle, err := purego.Dlopen("libcups.so.2", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			cupsError = fmt.Errorf("%w: %w", ErrPrintUnsupported, err)
			return
		}
		var api cupsAPI
		value := reflect.ValueOf(&api).Elem()
		for index := 0; index < value.NumField(); index++ {
			address, err := purego.Dlsym(handle, value.Type().Field(index).Tag.Get("symbol"))
			if err != nil {
				cupsError = fmt.Errorf("%w: %w", ErrPrintUnsupported, err)
				purego.Dlclose(handle)
				return
			}
			purego.RegisterFunc(value.Field(index).Addr().Interface(), address)
		}
		cups = api
	})
	return cupsError
}

func (app *nativeApp) showPrinterProperties(ctx context.Context, owner *nativeWindow, name string) error {
	if app.isClosed() || owner != nil && owner.isClosed() {
		return ErrClosed
	}
	return ErrPrintUnsupported
}

func (window *nativeWindow) showPrinterProperties(ctx context.Context, name string) error {
	return window.app.showPrinterProperties(ctx, window, name)
}

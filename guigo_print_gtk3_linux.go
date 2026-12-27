//go:build linux && !android && cgo && (loong64 || (guigo_gtk3 && (amd64 || arm64)))

package guigo

/*
#include <stdlib.h>
#include "guigo_gtk3_linux.h"
*/
import "C"

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

type gtk3PrintJob struct {
	window *nativeWindow
	token  *printToken
	result chan error
}

var gtk3PrintJobs sync.Map
var gtk3NextPrint atomic.Uint64

func (window *nativeWindow) printCapabilities(ctx context.Context) (PrintCapabilities, error) {
	if window.closed.Load() {
		return PrintCapabilities{}, ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return PrintCapabilities{}, err
	}
	return PrintCapabilities{SystemDialog: true, DialogCompletion: true, Direct: true, PageRanges: true, DeviceSettings: true}, nil
}

func (window *nativeWindow) showPrintDialog(ctx context.Context, kind PrintDialogKind) error {
	if kind != PrintDialogSystem {
		return ErrPrintUnsupported
	}
	_, err := window.runPrint(ctx, PrintOptions{}, true)
	return err
}

func (window *nativeWindow) print(ctx context.Context, options PrintOptions) (PrintResult, error) {
	return window.runPrint(ctx, options, false)
}

func (window *nativeWindow) printing() bool {
	return !window.closed.Load() && window.printTrack.activeNow()
}

func (window *nativeWindow) waitPrint(ctx context.Context) error {
	if window.closed.Load() {
		return ErrClosed
	}
	return window.printTrack.wait(ctx, window.pageCtx.Done())
}

func (window *nativeWindow) runPrint(ctx context.Context, options PrintOptions, dialog bool) (PrintResult, error) {
	if err := ctx.Err(); err != nil {
		return PrintResult{}, err
	}
	if window.closed.Load() || window.pageCtx.Err() != nil {
		return PrintResult{}, ErrClosed
	}
	if options.HeadersFooters != nil && *options.HeadersFooters || options.Backgrounds != nil {
		return PrintResult{}, ErrPrintUnsupported
	}
	if !dialog && options.PaperID != "" {
		paper, err := resolveCUPSPaper(ctx, options.Printer, options.PaperID)
		if err != nil {
			return PrintResult{}, err
		}
		options.Width, options.Height = paper.Width, paper.Height
		if err := validatePrintMargins(options.Width, options.Height, options.Orientation, options.Margins); err != nil {
			return PrintResult{}, err
		}
	}
	token, ok := window.printTrack.begin()
	if !ok {
		return PrintResult{}, ErrPrintBusy
	}
	keys, values := []string{}, []string{}
	set := func(key, value string) {
		if value != "" {
			keys = append(keys, key)
			values = append(values, value)
		}
	}
	set("printer", options.Printer)
	set("print-pages", "all")
	set("page-set", "all")
	set("reverse", "false")
	set("orientation", string(options.Orientation))
	if options.Copies > 0 {
		set("n-copies", strconv.Itoa(options.Copies))
	}
	if options.Scale > 0 {
		set("scale", strconv.FormatFloat(options.Scale*100, 'g', -1, 64))
	}
	if options.PagesPerSide > 0 {
		set("number-up", strconv.Itoa(options.PagesPerSide))
	}
	if options.Collation != "" {
		set("collate", strconv.FormatBool(options.Collation == PrintCollationCollated))
	}
	if options.Color != "" {
		set("use-color", strconv.FormatBool(options.Color == PrintColorModeColor))
	}
	set("duplex", map[PrintDuplex]string{PrintDuplexSimplex: "simplex", PrintDuplexLongEdge: "horizontal", PrintDuplexShortEdge: "vertical"}[options.Duplex])
	if options.PageRanges != "" {
		ranges, err := printPageRanges(options.PageRanges)
		if err != nil {
			window.printTrack.end(token)
			return PrintResult{}, err
		}
		parts := make([]string, len(ranges))
		for index, span := range ranges {
			parts[index] = fmt.Sprintf("%d-%d", span[0], span[1])
		}
		set("print-pages", "ranges")
		set("page-ranges", strings.Join(parts, ","))
	}
	keyData, valueData := C.CString(strings.Join(keys, "\n")), C.CString(strings.Join(values, "\n"))
	defer C.free(unsafe.Pointer(keyData))
	defer C.free(unsafe.Pointer(valueData))
	margins := PrintMargins{}
	if options.Margins != nil {
		margins = *options.Margins
	}
	orientation := C.int(-1)
	if options.Orientation != "" {
		orientation = cBool(options.Orientation == PrintOrientationLandscape)
	}
	id := gtk3NextPrint.Add(1)
	job := &gtk3PrintJob{window: window, token: token, result: make(chan error, 1)}
	gtk3PrintJobs.Store(id, job)
	started := C.guigo3Print(C.ulonglong(id), cBool(dialog), keyData, valueData,
		C.double(options.Width), C.double(options.Height), orientation,
		cBool(options.Margins != nil), C.double(margins.Top), C.double(margins.Right), C.double(margins.Bottom), C.double(margins.Left))
	if started == 0 {
		gtk3PrintJobs.Delete(id)
		window.printTrack.end(token)
		return PrintResult{}, ErrClosed
	}
	select {
	case err := <-job.result:
		return PrintResult{Submitted: err == nil}, err
	case <-ctx.Done():
		return PrintResult{}, ctx.Err()
	case <-window.pageCtx.Done():
		return PrintResult{}, ErrClosed
	}
}

//export guigo3PrintFinished
func guigo3PrintFinished(id C.ulonglong, status C.int, message *C.char) {
	value, exists := gtk3PrintJobs.LoadAndDelete(uint64(id))
	if !exists {
		return
	}
	job := value.(*gtk3PrintJob)
	job.window.printTrack.end(job.token)
	var err error
	switch status {
	case 1:
		err = ErrCanceled
	case 2:
		err = fmt.Errorf("printing failed: %s", C.GoString(message))
	case 3:
		err = ErrClosed
	}
	job.result <- err
}

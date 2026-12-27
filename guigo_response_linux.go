// Copyright 2026 肖其顿 (XIAO QI DUN)
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build !android && (((amd64 || arm64) && (!guigo_gtk3 || cgo)) || (loong64 && cgo))

package guigo

import (
	"net/http"
	"strconv"
	"strings"
)

// linuxHeaderSpec 聚合http.Header与扁平头字段，支持免Clone与零Header映射直出
type linuxHeaderSpec struct {
	header        http.Header
	contentType   string
	cacheControl  string
	etag          string
	rawHeaders    string
	contentLength int64
	omitLength    bool
}

// linuxHeaderSpecFromResource 从Resource提取无需克隆Header的响应头规格
// 入参: res 资源响应, contentLength 待补齐长度，负值不补齐, omitLength 是否剔除Content-Length
// 返回: linuxHeaderSpec 响应头规格
func linuxHeaderSpecFromResource(res *Resource, contentLength int64, omitLength bool) linuxHeaderSpec {
	return linuxHeaderSpec{
		header:        res.Header,
		contentType:   res.ContentType,
		cacheControl:  res.CacheControl,
		etag:          res.ETag,
		rawHeaders:    res.RawHeaders,
		contentLength: contentLength,
		omitLength:    omitLength,
	}
}

// applyLinuxHeaderSpecToMap 将响应头规格写入标准http.Header，供管道回退路径使用
// 入参: dst 目标响应头映射, spec 响应头规格
func applyLinuxHeaderSpecToMap(dst http.Header, spec linuxHeaderSpec) {
	hasCT, hasCC, hasETag, hasLength := false, false, false, false
	for key, values := range spec.header {
		if !validHeaderKey(key) {
			continue
		}
		isLength := strings.EqualFold(key, "Content-Length")
		if isLength && spec.omitLength {
			continue
		}
		isCT := strings.EqualFold(key, "Content-Type")
		isCC := strings.EqualFold(key, "Cache-Control")
		isETag := strings.EqualFold(key, "ETag")
		for _, v := range values {
			if !validHeaderValue(v) {
				continue
			}
			if isLength {
				hasLength = true
			} else if isCT {
				hasCT = true
			} else if isCC {
				hasCC = true
			} else if isETag {
				hasETag = true
			}
			dst.Add(key, v)
		}
	}
	if spec.rawHeaders != "" {
		iterateRawHeaders(spec.rawHeaders, func(key, value string) {
			if headerHasValidKey(spec.header, key) {
				return
			}
			if strings.EqualFold(key, "Content-Length") {
				if spec.omitLength {
					return
				}
				hasLength = true
			} else if strings.EqualFold(key, "Content-Type") {
				hasCT = true
			} else if strings.EqualFold(key, "Cache-Control") {
				hasCC = true
			} else if strings.EqualFold(key, "ETag") {
				hasETag = true
			}
			dst.Add(key, value)
		})
	}
	if !hasCT && spec.contentType != "" && validHeaderValue(spec.contentType) {
		dst.Set("Content-Type", spec.contentType)
	}
	if !hasCC && spec.cacheControl != "" && validHeaderValue(spec.cacheControl) {
		dst.Set("Cache-Control", spec.cacheControl)
	}
	if !hasETag && spec.etag != "" && validHeaderValue(spec.etag) {
		dst.Set("ETag", spec.etag)
	}
	if !spec.omitLength && !hasLength && spec.contentLength >= 0 {
		dst.Set("Content-Length", strconv.FormatInt(spec.contentLength, 10))
	}
}

// normalizeLinuxStatus 规范化Linux原生HTTP响应状态码
// 入参: status 原始状态码
// 返回: int 合法状态码
func normalizeLinuxStatus(status int) int {
	if status == 0 {
		return http.StatusOK
	}
	if status < 200 || status > 599 {
		return http.StatusInternalServerError
	}
	return status
}

// linuxCallResponse 管理回包缓冲和发送失败时的调用清理。
func linuxCallResponse(calls *callQueue, call *pendingCall, outcome callOutcome, rawMode bool) *Resource {
	if rawMode {
		return buildCallRawResource(outcome)
	}
	jb, respData, ok := marshalReplyBuffer(outcome.reply)
	var onFail func()
	if outcome.reply.NeedAck {
		if !ok {
			calls.finish(call)
		} else {
			onFail = func() { calls.finish(call) }
		}
	}
	return &Resource{
		StatusCode:   http.StatusOK,
		ContentType:  "application/json",
		CacheControl: "no-store",
		Bytes:        respData,
		onDone:       func() { releaseJSONBuffer(jb) },
		onFail:       onFail,
	}
}

package lang

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"server-api/internal/global"

	"github.com/gin-gonic/gin"

	"github.com/gomooth/pkg/http/restful"

	"github.com/redis/go-redis/v9"

	"github.com/gomooth/xerror/xcode"

	"golang.org/x/sync/singleflight"

	"golang.org/x/text/language"
)

var single singleflight.Group

var supportedLanguages = make([]language.Tag, 0)

const (
	msgKeyFormat = "lang:%s:%d"
)

func getMsgKey(language language.Tag, code int) string {
	return fmt.Sprintf(msgKeyFormat, language.String(), code)
}

// Handler 返回支持语言与错误消息处理器（pkg restful v0.4.0 契约：ctx 首参
// ——请求链路随错误翻译传入，缓存查询挂请求 span）。
func Handler() ([]language.Tag, func(ctx context.Context, code int, lang language.Tag) string) {
	return supportedLanguages, langHandle()
}

// langHandle 返回消息查询闭包。ctx 由调用方传入（请求链路）；
// singleflight 以 (lang, code) 消息键合并——并发同键共取一次，异键不串
// 台（合并期间用首个请求的 ctx，缓存取文案语义无损）。
func langHandle() func(ctx context.Context, code int, lang language.Tag) string {
	return func(ctx context.Context, code int, lang language.Tag) string {
		v, err, _ := single.Do(getMsgKey(lang, code), func() (any, error) {
			cacheManager, err := global.StringCacheManager()
			if nil != err {
				slog.WarnContext(ctx, "get Cache Manager failed", "lang", lang, "code", code, "err", err)
				return "", nil
			}
			return cacheManager.Get(ctx, getMsgKey(lang, code))
		})

		if nil != err {
			if !errors.Is(err, redis.Nil) {
				slog.ErrorContext(ctx, "get lang failed", "lang", lang, "err", err)
			}
			return ""
		}

		return v.(string)
	}
}

// Content 获得语言包对应文字
// 请求头中必须包含 `X-Language` 才可以
func Content(ctx context.Context, code xcode.XCode) string {
	gtx, ok := ctx.(*gin.Context)
	if !ok {
		slog.ErrorContext(ctx, "parse header failed in lang.Content")
		return ""
	}

	lang := detectLanguage(gtx)
	msg := langHandle()(ctx, code.Code(), lang)
	if len(msg) == 0 {
		return code.String()
	}
	return msg
}

func detectLanguage(ctx *gin.Context) language.Tag {
	supported := supportedLanguages
	if len(supported) == 0 {
		return language.Chinese
	}

	lang := ctx.GetHeader(restful.LangHeaderKey)
	if len(lang) == 0 {
		lang = ctx.GetHeader("Accept-Language")
	}
	if len(lang) == 0 {
		return language.Chinese
	}

	tags, _, err := language.ParseAcceptLanguage(lang)
	if err != nil || len(tags) == 0 {
		return language.Chinese
	}

	// 匹配支持的语言
	matcher := language.NewMatcher(supported)

	tag, _, _ := matcher.Match(tags...)
	return tag
}

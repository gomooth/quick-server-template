package lang

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"server-api/internal/global"
	"server-api/internal/store/langstore"

	"github.com/eko/gocache/lib/v4/cache"
	"github.com/eko/gocache/lib/v4/store"

	"github.com/gomooth/pkg/storage"
	"github.com/gomooth/utils/sliceutil"
	"github.com/gomooth/utils/valutil"

	"github.com/gomooth/xerror"

	"golang.org/x/text/language"
)

func Init(ctx context.Context) error {
	if !global.Config().Data.Cache.Enabled {
		slog.WarnContext(ctx, "lang init skip, because cache is disabled")
		return nil
	}

	cacheManager, err := global.StringCacheManager()
	if nil != err {
		return xerror.Wrap(err, "get cache manager failed")
	}
	// 清空旧缓存
	_ = cacheManager.Invalidate(ctx, store.WithInvalidateTags([]string{"lang"}))

	// 先缓存本地文件
	if err := initForLocal(ctx, cacheManager); nil != err {
		return err
	}

	// 再使用 db 覆盖
	if err := initForMysql(ctx, cacheManager); nil != err {
		return err
	}

	// 去重
	supportedLanguages = sliceutil.Unique(supportedLanguages)

	return nil
}

func initForMysql(ctx context.Context, cacheManager *cache.Cache[string]) error {
	if !global.Config().Data.Persistent.Enabled {
		slog.DebugContext(ctx, "lang init for mysql, but database disabled, skip")
		return nil
	}

	db, err := global.Database().Get("platform")
	if nil != err {
		return xerror.Wrap(err, "get db for lang init failed")
	}

	// 持久化经 langstore 设施（shared 层零 gorm，分页收在 store 内）
	records, err := langstore.LoadAll(ctx, db)
	if nil != err {
		return xerror.Wrap(err, "lang load from db failed")
	}

	supportedSet := map[language.Tag]struct{}{}
	for _, record := range records {
		tag, err := language.Parse(record.Lang)
		if err != nil {
			tag = language.English
		}

		supportedSet[tag] = struct{}{}

		key := getMsgKey(tag, record.Code)

		if err := cacheManager.Set(ctx, key, record.Content,
			store.WithTags([]string{"lang", tag.String()}),
			store.WithExpiration(0), // 永不过期
		); err != nil {
			return xerror.Wrapf(err, "lang set failed: lang=%s, code=%d, msg=%s", tag, record.Code, record.Content)
		}
	}
	for tag := range supportedSet {
		supportedLanguages = append(supportedLanguages, tag)
	}

	return nil
}

func initForLocal(ctx context.Context, cacheManager *cache.Cache[string]) error {
	langPath := storage.Disk("langs")
	langDir, err := langPath.Path()
	if err != nil {
		return xerror.Wrap(err, "get lang path failed")
	}
	files, err := filepath.Glob(langDir + "/*.json")
	if err != nil {
		return err
	}

	// 模块语言文件（spec §9.4：文案随模块走，删模块连文案删干净）。
	// base 名同为语言标识，走同一加载管线
	files = append(files, langFilesUnder("modules")...)

	supportedSet := map[language.Tag]struct{}{}
	for _, file := range files {
		lang := filepath.Base(file[:len(file)-5]) // 移除 .json
		tag, err := language.Parse(lang)
		if err != nil {
			continue
		}

		supportedSet[tag] = struct{}{}

		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}

		var contents map[string]string
		if err := json.Unmarshal(data, &contents); err != nil {
			return err
		}

		for codeStr, msg := range contents {
			code := valutil.Int(codeStr)
			key := getMsgKey(tag, code)
			if err := cacheManager.Set(ctx, key, msg,
				store.WithTags([]string{"lang", tag.String()}),
				store.WithExpiration(0), // 永不过期
			); err != nil {
				//global.Log.Errorf("lang set failed: lang=%s, code=%d, msg=%s", language, k, msg)
				return xerror.Wrapf(err, "lang set failed: lang=%s, code=%d, msg=%s", tag, code, msg)
			}
		}
	}
	for tag := range supportedSet {
		supportedLanguages = append(supportedLanguages, tag)
	}

	return nil
}

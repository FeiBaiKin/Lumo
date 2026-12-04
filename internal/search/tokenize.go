package search

import (
	"strings"
	"unicode"
)

// tokenPrefix 是写入 FULLTEXT 索引前加在每个词元前的 ASCII 前缀。
//
// 作用有二：把 1~2 字词元（单字、汉字二元组、go/ai 等短拉丁词）拉长到至少 3 字符，
// 绕开 InnoDB 默认 innodb_ft_min_token_size=3；同时避免命中默认英文停用词表，
// 从而无需改动数据库 my.cnf 或安装外部插件即可开箱支持中日韩与短词检索。
const tokenPrefix = "tk"

// maxTokens 是单个字段的词元上限，控制单行索引体积。
const maxTokens = 60000

// maxTokenRunes 是单个拉丁词的长度上限：更长的多半是 base64 或哈希，进索引只是噪音。
const maxTokenRunes = 64

// maxQueryTokens 是查询串的词元上限，防止有人拿一整篇文章当关键词提交。
const maxQueryTokens = 64

// segment 是一段连续同类字符切出的词元。
//
// 查询侧需要知道哪些词元原本挨在一起，才能用短语匹配还原相邻关系，
// 故切词的原语按段返回，Tokenize 只是把它摊平。
type segment struct {
	tokens []string
	// cjk 为真表示该段是中日韩文字，词元为二元组。
	cjk bool
	// single 为真表示该段只有一个 CJK 字，没能切出任何二元组。
	single bool
}

// Tokenize 把一段文本切成检索用的词元。
//
// 中日韩文字按二元组切分（「全文搜索」→ 全文 / 文搜 / 搜索），拉丁字母与数字
// 按连续串切分并转小写，其余字符一律当分隔符。
func Tokenize(text string) []string {
	segments := scan(text)
	out := make([]string, 0, 16)
	for _, seg := range segments {
		for _, token := range seg.tokens {
			if len(out) >= maxTokens {
				return out
			}
			out = append(out, token)
		}
	}
	return out
}

// IndexText 把一段文本切成带前缀的空格分隔词元串，直接写入 FULLTEXT 索引列。
func IndexText(text string) string {
	tokens := Tokenize(text)
	if len(tokens) == 0 {
		return ""
	}
	var b strings.Builder
	for i, token := range tokens {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(tokenPrefix)
		b.WriteString(token)
	}
	return b.String()
}

// BooleanQuery 把用户输入转成 InnoDB FULLTEXT BOOLEAN MODE 的两组查询串：
//
//   - required：每段带 `+`，用于 WHERE 过滤，要求全部段落均出现；
//   - scored：不带 `+`，用于标题 / 摘要 / 正文分列加权打分，防止跨列命中时单列得分为 0。
//
// 同一段多字 CJK 切出的二元组用双引号短语相连，要求二元组在原文相邻；
// 单个 CJK 字退化为前缀通配 `tk<字>*`。无可用词元时两者均返回空串。
func BooleanQuery(text string) (required, scored string) {
	segments := scan(text)
	reqParts := make([]string, 0, len(segments))
	scoreParts := make([]string, 0, len(segments))
	budget := maxQueryTokens

	for _, seg := range segments {
		if len(seg.tokens) == 0 || budget <= 0 {
			break
		}
		tokens := seg.tokens
		if len(tokens) > budget {
			tokens = tokens[:budget]
		}
		budget -= len(tokens)

		var expr string
		switch {
		case seg.single:
			expr = tokenPrefix + tokens[0] + "*"
		case seg.cjk && len(tokens) > 1:
			prefixed := make([]string, len(tokens))
			for i, token := range tokens {
				prefixed[i] = tokenPrefix + token
			}
			expr = `"` + strings.Join(prefixed, " ") + `"`
		default:
			expr = tokenPrefix + tokens[0]
		}
		reqParts = append(reqParts, "+"+expr)
		scoreParts = append(scoreParts, expr)
	}
	return strings.Join(reqParts, " "), strings.Join(scoreParts, " ")
}

// scan 按「连续同类字符」把文本分段切词。
func scan(text string) []segment {
	var (
		out  []segment
		run  []rune
		cjk  bool
		have bool // run 里是否已有字符，用于区分「换了类别」与「刚开始」
	)

	flush := func() {
		if !have || len(run) == 0 {
			run, have = run[:0], false
			return
		}
		if cjk {
			out = append(out, cjkSegment(run))
		} else if token := wordToken(run); token != "" {
			out = append(out, segment{tokens: []string{token}})
		}
		run, have = run[:0], false
	}

	for _, r := range text {
		switch {
		case isCJK(r):
			if have && !cjk {
				flush()
			}
			cjk, have = true, true
			run = append(run, r)
		case isWordRune(r):
			if have && cjk {
				flush()
			}
			cjk, have = false, true
			run = append(run, unicode.ToLower(r))
		default:
			flush()
		}
	}
	flush()
	return out
}

// cjkSegment 把一段 CJK 文字切成二元组；只有一个字时原样保留并标记 single。
func cjkSegment(run []rune) segment {
	if len(run) == 1 {
		return segment{tokens: []string{string(run)}, cjk: true, single: true}
	}
	tokens := make([]string, 0, len(run)-1)
	for i := 0; i+1 < len(run); i++ {
		tokens = append(tokens, string(run[i:i+2]))
	}
	return segment{tokens: tokens, cjk: true}
}

// wordToken 把一段拉丁字母或数字收成一个词元，超长的直接丢弃。
func wordToken(run []rune) string {
	if len(run) > maxTokenRunes {
		return ""
	}
	return string(run)
}

// isCJK 判断是否为按字切分的东亚文字。
func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r)
}

// isWordRune 判断是否为构成词的字符。
func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

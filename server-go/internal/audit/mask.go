package audit

import (
	"bytes"
	"encoding/json"
	"strings"
)

const (
	maskValue    = "******"
	maxParamsLen = 2000
	truncated    = "...(已截断)"
)

func sensitive(name string) bool {
	l := strings.ToLower(name)
	return l == "captchacode" || strings.Contains(l, "password") || strings.Contains(l, "secret") || strings.Contains(l, "token")
}

// Param 是一个按顺序输出的参数。
type Param struct {
	Name  string
	Value any
}

// MaskParams 把参数转成 JSON：密码、密钥、Token 打码，过长截断。raw JSON 用 json.RawMessage 传入。
func MaskParams(params []Param) string {
	if len(params) == 0 {
		return ""
	}
	var b bytes.Buffer
	b.WriteByte('{')
	for i, p := range params {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(p.Name)
		b.Write(k)
		b.WriteByte(':')
		if sensitive(p.Name) {
			b.WriteString(`"` + maskValue + `"`)
			continue
		}
		v := p.Value
		if raw, ok := v.(json.RawMessage); ok {
			var tree any
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			if dec.Decode(&tree) != nil {
				b.WriteString("null")
				continue
			}
			v = mask(tree)
		}
		out, err := marshal(v)
		if err != nil {
			b.WriteString("null")
			continue
		}
		b.Write(out)
	}
	b.WriteByte('}')
	s := b.String()
	if len([]rune(s)) <= maxParamsLen {
		return s
	}
	return string([]rune(s)[:maxParamsLen]) + truncated
}

func mask(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if sensitive(k) {
				t[k] = maskValue
			} else {
				t[k] = mask(child)
			}
		}
	case []any:
		for i, child := range t {
			t[i] = mask(child)
		}
	}
	return v
}

func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}
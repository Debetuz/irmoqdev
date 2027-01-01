package api

import (
	"errors"
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"
)

// YAML tugunlarini tahrirlaş: kalit qöyiş va langarlar (`&nom`, `*nom`, `<<: *nom`). Langarli tugun joyida
// özgartirilsa unga ulangan boşqa joylar ham özgaradi, şuning uçun özgarişlar nusxada qilinadi (yamlOwn), langarsiz qolgan
// havolalarni esa oxirida yamlSettle eski qiymatiga almaştiradi.

func yamlScalar(tag, v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: v}
}

// parseYAMLMap - tahrir uçun oçilgan fayl: yuqorisi xarita va hamma havolasi töliq oçiladi (özini öz içiga olgan langarda
// yamlFlat tugamas edi, uni faqat qiymatga oçiş topadi).
func parseYAMLMap(raw []byte) (*yaml.Node, error) {
	var whole any
	if err := yaml.Unmarshal(raw, &whole); err != nil {
		return nil, fmt.Errorf("mavjud YAML tahlil qilinmadi: %w", err)
	}
	doc := &yaml.Node{}
	if err := yaml.Unmarshal(raw, doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("mavjud YAML tahlil qilinmadi: xarita kutilgan")
	}
	return doc, nil
}

// yamlPin - kalit qiymatining joyida özgartirsa böladigan xaritasi: langar yoki `<<` orqali olingani hujjatning öziga
// köçiriladi, unga ulangan boşqa joylar eski holida qoladi. Xarita bölmasa - böş xarita.
func yamlPin(m *yaml.Node, k string) *yaml.Node {
	v := yamlValue(m, k)
	if v == nil || v.Kind != yaml.MappingNode {
		v = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	v = yamlOwn(v)
	setYAMLKey(m, k, v)
	return v
}

// setYAMLKey - xaritadagi kalit; v = nil bölsa olib taşlanadi. Kalit `<<` orqali ham kelayotgan bölsa xarita langardan ajraladi:
// aks holda öçirilgan qiymat meros bölib qaytardi.
func setYAMLKey(m *yaml.Node, k string, v *yaml.Node) {
	j := mapKey(m, k)
	switch {
	case v == nil:
		if j >= 0 {
			m.Content = slices.Delete(slices.Clone(m.Content), j, j+2)
		}
		if own := yamlOwn(m); mapKey(own, k) >= 0 {
			m.Content = own.Content
			setYAMLKey(m, k, nil)
		}
	case j >= 0:
		m.Content[j+1] = v
	default:
		m.Content = append(m.Content, yamlScalar("!!str", k), v)
	}
}

// yamlKey - kalit matni; havola (`*nom: ...`) bölsa langardagi qiymat.
func yamlKey(n *yaml.Node) string {
	if n.Kind == yaml.AliasNode {
		return n.Alias.Value
	}
	return n.Value
}

func isYAMLMerge(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Value == "<<" && n.ShortTag() == "!!merge"
}

// yamlValue - xaritadagi kalitning qiymati, `<<` orqali olingani ham. Havola yoki meros bölsa - mustaqil nusxa; kalit yöq
// yoki qiymati böş (null) bölsa - nil.
func yamlValue(m *yaml.Node, key string) *yaml.Node {
	i := mapKey(m, key)
	if i < 0 {
		if m = yamlOwn(m); mapKey(m, key) < 0 {
			return nil
		}
		i = mapKey(m, key)
	}
	v := m.Content[i+1]
	if v.Kind == yaml.AliasNode {
		v = yamlFlat(v)
	}
	if v.ShortTag() == "!!null" {
		return nil
	}
	return v
}

// yamlOwn - tugunning öz kalitlari bilan özgartirsa böladigan nusxasi: langari yöq, `<<` oçilgan (mahalliy kalit ustun). Öz
// qiymatlari asl nusxadagi tugunlarning özi, boşqa joydan olinganlari - mustaqil nusxa.
func yamlOwn(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode {
		return yamlFlat(n.Alias)
	}
	c := *n
	c.Anchor, c.Content = "", slices.Clone(n.Content)
	if n.Kind != yaml.MappingNode || !slices.ContainsFunc(n.Content, isYAMLMerge) {
		return &c
	}
	c.Content = nil
	var merged []*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		switch {
		case !isYAMLMerge(k):
			c.Content = append(c.Content, k, v)
		case v.Kind == yaml.SequenceNode:
			merged = append(merged, v.Content...)
		default:
			merged = append(merged, v)
		}
	}
	for _, x := range merged {
		if x = yamlFlat(x); x.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(x.Content); i += 2 {
			if mapKey(&c, yamlKey(x.Content[i])) < 0 {
				c.Content = append(c.Content, x.Content[i], x.Content[i+1])
			}
		}
	}
	return &c
}

// yamlFlat - töliq mustaqil nusxa: içidagi hamma havola va `<<` oçiladi, langarlar yöq. Faqat töliq oçilişi tekşirilgan fayl
// uçun: özini öz içiga olgan langarda tugamaydi.
func yamlFlat(n *yaml.Node) *yaml.Node {
	c := yamlOwn(n)
	for i, x := range c.Content {
		c.Content[i] = yamlFlat(x)
	}
	return c
}

// yamlCopy - hujjatning alohida nusxasi: havolalar nusxadagi langarlarga ulanadi, hujjatda yöq langarga ulangani asl
// tugunida qoladi (yamlSettle uni qiymatiga almaştiradi).
func yamlCopy(doc *yaml.Node) *yaml.Node {
	twins := map[*yaml.Node]*yaml.Node{}
	var links []*yaml.Node
	var walk func(*yaml.Node) *yaml.Node
	walk = func(n *yaml.Node) *yaml.Node {
		c := *n
		twins[n] = &c
		if c.Alias != nil {
			links = append(links, &c)
		}
		c.Content = slices.Clone(n.Content)
		for i, x := range c.Content {
			c.Content[i] = walk(x)
		}
		return &c
	}
	root := walk(doc)
	for _, l := range links {
		if t := twins[l.Alias]; t != nil {
			l.Alias = t
		}
	}
	return root
}

// yamlSettle - tahrirdan keyin çaqiriladi: langari hujjatda qolmagan yoki özidan keyinga ötgan havolalar örniga mustaqil nusxa
// qöyadi. Qolgan langar va havolalarga tegilmaydi.
func yamlSettle(doc *yaml.Node) {
	seen := map[string]*yaml.Node{}
	lost := func(n *yaml.Node) bool { return n.Kind == yaml.AliasNode && seen[n.Value] != n.Alias }
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Anchor != "" {
			seen[n.Anchor] = n
		}
		for i := 0; n.Kind == yaml.MappingNode && i+1 < len(n.Content); i += 2 {
			if v := n.Content[i+1]; isYAMLMerge(n.Content[i]) && (lost(v) || slices.ContainsFunc(v.Content, lost)) {
				n.Content = yamlOwn(n).Content
				break
			}
		}
		for i, c := range n.Content {
			if lost(c) {
				n.Content[i] = yamlFlat(c)
			} else {
				walk(c)
			}
		}
	}
	walk(doc)
}

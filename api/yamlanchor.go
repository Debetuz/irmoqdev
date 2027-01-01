package api

import (
	"slices"

	"gopkg.in/yaml.v3"
)

// YAML tugunlarini tahrirlaş: kalit qöyiş va langarlar (`&nom`, `*nom`, `<<: *nom`). Langarli tugun joyida
// özgartirilsa unga ulangan boşqa joylar ham özgaradi, şuning uçun özgarişlar nusxada qilinadi (yamlOwn), langarsiz qolgan
// havolalarni esa oxirida yamlSettle eski qiymatiga almaştiradi.

func yamlScalar(tag, v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: v}
}

// setYAMLKey - xaritadagi kalit; v = nil bölsa olib taşlanadi.
func setYAMLKey(m *yaml.Node, k string, v *yaml.Node) {
	j := mapKey(m, k)
	switch {
	case j >= 0 && v == nil:
		m.Content = append(m.Content[:j], m.Content[j+2:]...)
	case j >= 0:
		m.Content[j+1] = v
	case v != nil:
		m.Content = append(m.Content, yamlScalar("!!str", k), v)
	}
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
			if mapKey(&c, x.Content[i].Value) < 0 {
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

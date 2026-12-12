// Package build хранит модель сборки и XML независимо от транспортов.
package build

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

const MaxXMLSize = 1 << 20

type part struct {
	element *element
	text    string
	comment []byte
}

type element struct {
	name  xml.Name
	attrs []xml.Attr
	parts []part
}

const progressionCommentPrefix = " PoB II progression: "

type Document struct {
	root        *element
	progression string
}

func Parse(data []byte) (*Document, error) {
	if len(data) == 0 || len(data) > MaxXMLSize || !utf8.Valid(data) {
		return nil, fmt.Errorf("XML: нужен корректный UTF-8 размером до 1 МиБ")
	}
	var parser documentParser
	if err := parser.read(data); err != nil {
		return nil, err
	}
	if parser.root == nil || parser.root.name.Local != "PathOfBuilding2" || parser.root.name.Space != "" {
		return nil, fmt.Errorf("ожидается корень PathOfBuilding2")
	}
	doc := &Document{root: parser.root, progression: parser.progression}
	if _, err := doc.Model(); err != nil {
		return nil, err
	}
	return doc, nil
}

type documentParser struct {
	root        *element
	stack       []*element
	progression string
}

func (p *documentParser) read(data []byte) error {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for count := 1; ; count++ {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("повреждённый XML: %w", err)
		}
		if count > 20000 {
			return fmt.Errorf("слишком много элементов XML")
		}
		if err := p.consume(token); err != nil {
			return err
		}
	}
}

func (p *documentParser) currentElement() *element {
	if len(p.stack) == 0 {
		return nil
	}
	return p.stack[len(p.stack)-1]
}

func (p *documentParser) consume(token xml.Token) error {
	switch value := token.(type) {
	case xml.StartElement:
		return p.startElement(value)
	case xml.EndElement:
		p.stack = p.stack[:len(p.stack)-1]
	case xml.CharData:
		if parent := p.currentElement(); parent != nil {
			parent.parts = append(parent.parts, part{text: string(value)})
		} else if strings.TrimSpace(string(value)) != "" {
			return fmt.Errorf("текст вне корня XML")
		}
	case xml.Comment:
		p.addComment(value)
	case xml.Directive:
		return fmt.Errorf("директивы и DTD запрещены")
	case xml.ProcInst:
		if value.Target != "xml" || p.root != nil {
			return fmt.Errorf("инструкции обработки XML запрещены")
		}
	}
	return nil
}

func (p *documentParser) startElement(start xml.StartElement) error {
	if len(p.stack) >= 64 || len(start.Attr) > 128 {
		return fmt.Errorf("слишком сложный XML")
	}
	node := &element{name: start.Name, attrs: slices.Clone(start.Attr)}
	if err := validateAttributes(node); err != nil {
		return err
	}
	if parent := p.currentElement(); parent != nil {
		parent.parts = append(parent.parts, part{element: node})
	} else if p.root == nil {
		p.root = node
	} else {
		return fmt.Errorf("в XML несколько корней")
	}
	p.stack = append(p.stack, node)
	return nil
}

func (p *documentParser) addComment(comment xml.Comment) {
	if parent := p.currentElement(); parent != nil {
		parent.parts = append(parent.parts, part{comment: slices.Clone([]byte(comment))})
		return
	}
	if p.root != nil && strings.HasPrefix(string(comment), progressionCommentPrefix) {
		p.progression = string(comment)
	}
}

func validateAttributes(node *element) error {
	if node.name.Space != "" {
		return fmt.Errorf("пространства имён XML пока не поддерживаются")
	}
	seen := make(map[xml.Name]bool)
	for _, attr := range node.attrs {
		if attr.Name.Space != "" || attr.Name.Local == "xmlns" {
			return fmt.Errorf("пространства имён XML пока не поддерживаются")
		}
		if seen[attr.Name] {
			return fmt.Errorf("повтор атрибута XML %s", attr.Name.Local)
		}
		seen[attr.Name] = true
	}
	return nil
}

func (n *element) attr(name, fallback string) string {
	for _, a := range n.attrs {
		if a.Name.Local == name && a.Name.Space == "" {
			return a.Value
		}
	}
	return fallback
}

func (n *element) set(name, value string) {
	for i := range n.attrs {
		if n.attrs[i].Name.Local == name && n.attrs[i].Name.Space == "" {
			n.attrs[i].Value = value
			return
		}
	}
	n.attrs = append(n.attrs, xml.Attr{Name: xml.Name{Local: name}, Value: value})
}

func (n *element) children(name string) []*element {
	var result []*element
	for _, p := range n.parts {
		if p.element != nil && p.element.name.Local == name && p.element.name.Space == "" {
			result = append(result, p.element)
		}
	}
	return result
}

func (n *element) child(name string) (*element, error) {
	values := n.children(name)
	if len(values) > 1 {
		return nil, fmt.Errorf("повтор секции XML %s", name)
	}
	if len(values) == 0 {
		return nil, nil
	}
	return values[0], nil
}

func (n *element) content() string {
	var result strings.Builder
	for _, p := range n.parts {
		result.WriteString(p.text)
	}
	return result.String()
}

func encodeElement(encoder *xml.Encoder, node *element) error {
	attrs := slices.Clone(node.attrs)
	slices.SortFunc(attrs, func(a, b xml.Attr) int {
		if result := strings.Compare(a.Name.Space, b.Name.Space); result != 0 {
			return result
		}
		return strings.Compare(a.Name.Local, b.Name.Local)
	})
	start := xml.StartElement{Name: node.name, Attr: attrs}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	_, structural := layouts[node.name.Local]
	omitIndentation := structural && slices.ContainsFunc(node.parts, func(p part) bool { return p.element != nil })
	for _, p := range node.parts {
		if err := p.encode(encoder, omitIndentation); err != nil {
			return err
		}
	}
	return encoder.EncodeToken(start.End())
}

func (p part) encode(encoder *xml.Encoder, omitIndentation bool) error {
	switch {
	case p.element != nil:
		return encodeElement(encoder, p.element)
	case p.comment != nil:
		return encoder.EncodeToken(xml.Comment(p.comment))
	case omitIndentation && strings.TrimSpace(p.text) == "":
		return nil
	default:
		return encoder.EncodeToken(xml.CharData(p.text))
	}
}

func (d *Document) canonical() ([]byte, error) {
	var buffer bytes.Buffer
	encoder := xml.NewEncoder(&buffer)
	if err := encodeElement(encoder, d.root); err != nil {
		return nil, err
	}
	if err := encoder.Flush(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func (d *Document) Export() ([]byte, error) {
	return d.export(d.progression)
}

// ExportWithoutProgression отдаёт XML для расчёта, сохраняя план в снимке сессии.
func (d *Document) ExportWithoutProgression() ([]byte, error) {
	return d.export("")
}

func (d *Document) export(progression string) ([]byte, error) {
	content, err := d.canonical()
	if err != nil {
		return nil, err
	}
	content = appendProgression(content, progression)
	if len(content)+len(xml.Header)+1 > MaxXMLSize {
		return nil, fmt.Errorf("экспортированный XML превышает 1 МиБ")
	}
	return append([]byte(xml.Header), append(content, '\n')...), nil
}

func appendProgression(xml []byte, progression string) []byte {
	if progression == "" {
		return xml
	}
	xml = append(xml, "\n<!--"...)
	xml = append(xml, progression...)
	return append(xml, "-->"...)
}

func (d *Document) InputSHA256() (string, error) {
	content, err := d.canonical()
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(appendProgression(content, d.progression))
	return hex.EncodeToString(digest[:]), nil
}

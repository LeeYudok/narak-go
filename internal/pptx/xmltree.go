package pptx

import (
	"encoding/xml"
	"strings"
)

// node 는 OOXML 슬라이드 XML 을 다루기 위한 최소 DOM 트리 노드다.
// 원소 이름(local name)을 키로 하위 노드를 찾기 쉽게 단순화한다.
type node struct {
	Name     string
	Attr     []xml.Attr
	Children []*node
	Text     string
}

// parseTree 는 XML 문서 전체를 node 트리로 변환한다.
func parseTree(data []byte) (*node, error) {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var root *node
	var stack []*node
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{Name: t.Name.Local, Attr: t.Attr}
			if len(stack) == 0 {
				root = n
			} else {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.Text += string(t)
			}
		}
	}
	return root, nil
}

// getAttr 는 주어진 local 이름의 속성값을 반환한다. 없으면 빈 문자열.
func (n *node) getAttr(name string) string {
	for _, a := range n.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// findChild 는 직계 자식 중 주어진 이름의 첫 노드를 반환한다.
func (n *node) findChild(name string) *node {
	for _, c := range n.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// findDeep 는 하위 트리 전체에서 주어진 이름의 첫 노드를 깊이 우선으로 찾는다.
func (n *node) findDeep(name string) *node {
	if n.Name == name {
		return n
	}
	for _, c := range n.Children {
		if found := c.findDeep(name); found != nil {
			return found
		}
	}
	return nil
}

// findAll 는 주어진 이름과 일치하는 직계 자식 노드 목록을 반환한다.
func (n *node) findAll(name string) []*node {
	var out []*node
	for _, c := range n.Children {
		if c.Name == name {
			out = append(out, c)
		}
	}
	return out
}

// findAllDeep 는 하위 트리 전체에서 주어진 이름의 모든 노드를 깊이 우선으로 찾는다.
func (n *node) findAllDeep(name string) []*node {
	var out []*node
	if n.Name == name {
		out = append(out, n)
	}
	for _, c := range n.Children {
		out = append(out, c.findAllDeep(name)...)
	}
	return out
}

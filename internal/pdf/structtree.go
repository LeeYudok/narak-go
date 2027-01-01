package pdf

import "strings"

// structRole 은 구조 태그가 글에 준 구실이다. 태그가 없는 글은 제로값이다.
type structRole struct {
	// level 은 제목(H1~H6)의 단계다. 0 이면 제목 태그가 없다.
	level int
	// elem 은 제목 요소의 객체 번호다. 여러 줄이 같은 번호면 한 제목이다.
	elem uint64
	// plain 은 차례의 항목, 표의 칸, 설명처럼 제목이 아니라고 태그가 밝힌 글이다.
	plain bool
}

// structTree 는 문서의 StructTreeRoot 다.
type structTree struct {
	roleMap Dict // 문서가 정한 태그 이름 -> 표준 이름
	parents Dict // StructParents 번호 -> 표시된 글마다의 구조 요소
	roles   map[uint64]structRole
}

const (
	maxStructDepth  = 64
	maxRoleMapSteps = 8
)

// structure 는 문서의 구조 태그 트리다. 태그가 없으면 빈 트리다.
func (d *Document) structure() *structTree {
	if d.tags != nil {
		return d.tags
	}
	d.tags = &structTree{roles: map[uint64]structRole{}}
	catalog, err := resolveDict(d, d.root)
	if err != nil {
		return d.tags
	}
	root, err := resolveDict(d, catalog["StructTreeRoot"])
	if err != nil {
		return d.tags
	}
	if parents, err := resolveDict(d, root["ParentTree"]); err == nil {
		d.tags.parents = parents
	}
	if roles, err := resolveDict(d, root["RoleMap"]); err == nil {
		d.tags.roleMap = roles
	}
	return d.tags
}

// contentRoles 는 쪽이나 폼(owner)의 표시 번호(MCID)마다 구실을 돌려준다.
func (d *Document) contentRoles(owner Dict) []structRole {
	if _, ok := owner["StructParents"]; !ok {
		return []structRole{}
	}
	t := d.structure()
	if len(t.parents) == 0 {
		return []structRole{}
	}
	elems, ok := d.array(refObject(d.numberTreeValue(t.parents, resolveInt(d, owner["StructParents"]), 0)))
	if !ok {
		return []structRole{}
	}
	roles := make([]structRole, len(elems))
	for i, elem := range elems {
		if ref, ok := elem.asRef(); ok {
			roles[i] = d.structRole(ref)
		}
	}
	return roles
}

// numberTreeValue 는 번호 트리에서 key 의 값을 찾는다. 배열 참조가 아니면 빈 참조다.
func (d *Document) numberTreeValue(node Dict, key, depth int) Ref {
	if depth > maxStructDepth {
		return Ref{}
	}
	nums, _ := d.array(node["Nums"])
	for i := 0; i+1 < len(nums); i += 2 {
		if resolveInt(d, nums[i]) != key {
			continue
		}
		if ref, ok := nums[i+1].asRef(); ok {
			return ref
		}
	}
	kids, _ := d.array(node["Kids"])
	for _, k := range kids {
		kid, err := resolveDict(d, k)
		if err != nil {
			continue
		}
		if limits := d.numbers(kid, "Limits"); len(limits) == 2 && (float64(key) < limits[0] || float64(key) > limits[1]) {
			continue
		}
		if ref := d.numberTreeValue(kid, key, depth+1); ref != (Ref{}) {
			return ref
		}
	}
	return Ref{}
}

// structRole 은 구조 요소에서 뿌리까지 거슬러 올라가며 글의 구실을 정한다.
func (d *Document) structRole(ref Ref) structRole {
	t := d.structure()
	if role, ok := t.roles[ref.Num]; ok {
		return role
	}
	var role structRole
	generic := false // 단계가 없는 H 태그. 단계는 바깥 Sect 의 수다.
	cur := ref
	for range maxStructDepth {
		elem, err := resolveDict(d, refObject(cur))
		if err != nil {
			break
		}
		name := d.standardTag(elem)
		level := headingTagLevel(name)
		switch {
		case name == "TOCI" || name == "Caption" || name == "Note" || name == "Artifact" || name == "Index":
			role = structRole{plain: true}
			t.roles[ref.Num] = role
			return role
		case role.level > 0:
			if generic && name == "Sect" {
				role.level = min(role.level+1, 6)
			}
		case level > 0:
			role = structRole{level: level, elem: cur.Num}
			generic = name == "H"
		case name == "TD" || name == "TH":
			role.plain = true
		}
		parent, ok := elem["P"].asRef()
		if !ok || parent == cur {
			break
		}
		cur = parent
	}
	t.roles[ref.Num] = role
	return role
}

// headingTagLevel 은 제목 태그의 단계다. 제목 태그가 아니면 0 이다.
func headingTagLevel(name string) int {
	if name == "Title" || name == "H" {
		return 1
	}
	if digit, ok := strings.CutPrefix(name, "H"); ok && len(digit) == 1 && digit[0] >= '1' && digit[0] <= '6' {
		return int(digit[0] - '0')
	}
	return 0
}

// standardTag 는 구조 요소의 태그 이름이다. 문서가 정한 이름은 RoleMap 으로 푼다.
func (d *Document) standardTag(elem Dict) string {
	name, _ := resolveName(d, elem["S"])
	for range maxRoleMapSteps {
		mapped, ok := resolveName(d, d.structure().roleMap[name])
		if !ok || mapped == name || headingTagLevel(name) > 0 {
			break
		}
		name = mapped
	}
	return name
}

// clearUntrustedTags 는 글의 태반에 제목 태그가 붙은 문서에서 태그를 지운다.
// 본문까지 제목으로 단 문서라 태그로는 제목을 가릴 수 없다.
func clearUntrustedTags(pages []pageText) {
	heading, total := 0, 0
	for _, p := range pages {
		for _, r := range p.runs {
			n := len(r.Text)
			total += n
			if r.role.level > 0 {
				heading += n
			}
		}
	}
	if heading*5 <= total*2 {
		return
	}
	for _, p := range pages {
		for i := range p.runs {
			p.runs[i].role = structRole{}
		}
	}
}

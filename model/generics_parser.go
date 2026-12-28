package model

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxGenericDepth = 64

type genericsParser struct {
	input string
	pos   int
}

func newGenericsParser(input string) *genericsParser {
	return &genericsParser{
		input: input,
		pos:   0,
	}
}

func (p *genericsParser) eof() bool {
	return p.pos >= len(p.input)
}

func (p *genericsParser) peek() rune {
	if p.eof() {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(p.input[p.pos:])
	return r
}

func (p *genericsParser) next() rune {
	if p.eof() {
		return 0
	}
	r, size := utf8.DecodeRuneInString(p.input[p.pos:])
	p.pos += size
	return r
}

func (p *genericsParser) skipSpaces() {
	for !p.eof() {
		r, size := utf8.DecodeRuneInString(p.input[p.pos:])
		if !unicode.IsSpace(r) {
			return
		}
		p.pos += size
	}
}

// parseType := identifier [ "<" type { "," type } ">" ]
func (p *genericsParser) parseType(depth int) (*TypeNode, error) {
	if depth > maxGenericDepth {
		return nil, fmt.Errorf("maximum generic nesting depth (%d) exceeded", maxGenericDepth)
	}

	p.skipSpaces()
	name, err := p.parseIdentifier()
	if err != nil {
		return nil, err
	}

	node := &TypeNode{Name: name}

	// Handle array types
	if strings.HasPrefix(name, "[]") {
		node.Name = name[2:]
		node.IsArray = true
	}

	p.skipSpaces()
	if p.peek() != '<' {
		// no generics
		return node, nil
	}

	// parse generic arguments
	p.next() // consume '<'
	p.skipSpaces()

	for {
		arg, err := p.parseType(depth + 1)
		if err != nil {
			return nil, err
		}
		node.Args = append(node.Args, arg)

		p.skipSpaces()
		ch := p.peek()
		if ch == ',' {
			p.next()
			p.skipSpaces()
			continue
		}
		if ch == '>' {
			p.next() // consume '>'
			break
		}
		if ch == 0 {
			return nil, fmt.Errorf("unexpected end of input while parsing generic args")
		}
		return nil, fmt.Errorf("unexpected character %q at position %d", ch, p.pos)
	}

	return node, nil
}

// identifier is any run of non-space, non-delimiter characters
// delimiters: '<', '>', ',', whitespace
func (p *genericsParser) parseIdentifier() (string, error) {
	p.skipSpaces()
	start := p.pos
	for !p.eof() {
		r, size := utf8.DecodeRuneInString(p.input[p.pos:])
		if unicode.IsSpace(r) || strings.ContainsRune("<>,", r) {
			break
		}
		p.pos += size
	}
	if p.pos == start {
		return "", fmt.Errorf("expected identifier at position %d", p.pos)
	}
	return p.input[start:p.pos], nil
}

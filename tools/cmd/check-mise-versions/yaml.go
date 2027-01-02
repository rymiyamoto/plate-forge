package main

import (
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
	"strings"

	// lefthook.yml でメジャーごとに読み方が変わる書き方を見逃さないよう、lefthook 本体と同じメジャーにする
	"go.yaml.in/yaml/v3"
)

// マッピングはキーと値を交互に並べて持つので、2 つずつ読む
const keyValue = 2

var errNotMapping = errors.New("最上位がマッピング（キー: 値）でない")

// 2 つ目の文書は、使う側のバージョンによっては読まれ、検査をすり抜けるので、文書は 1 つだけにする
func yamlTopLevel(content string) (*yaml.Node, error) {
	dec := yaml.NewDecoder(strings.NewReader(content))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("1 つ目の文書: %w", err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("文書（---）が 2 つ以上ある")
	}
	// 成功した Decode の結果は必ず中身を 1 つ持つ文書なので、中身の種類だけを見る
	if doc.Content[0].Kind != yaml.MappingNode {
		return nil, errNotMapping
	}

	return doc.Content[0], nil
}

// エイリアス（*a）は、指す先の値にする
func resolveAlias(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.AliasNode {
		return n.Alias
	}

	return n
}

// マッピングでなければ何も返さない
func yamlPairs(n *yaml.Node) iter.Seq2[*yaml.Node, *yaml.Node] {
	return func(yield func(key, value *yaml.Node) bool) {
		if n.Kind != yaml.MappingNode {
			return
		}
		for pair := range slices.Chunk(n.Content, keyValue) {
			if !yield(resolveAlias(pair[0]), resolveAlias(pair[1])) {
				return
			}
		}
	}
}

// 無ければ空のノードを返し、続けて中をたどれるようにする
func yamlChild(n *yaml.Node, name string) *yaml.Node {
	for key, value := range yamlPairs(n) {
		if key.Value == name {
			return value
		}
	}

	return &yaml.Node{}
}

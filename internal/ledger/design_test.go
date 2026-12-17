package ledger

import (
	"strings"
	"testing"
)

// DesignCut は andon issue start と andon waiting list が共有する「Chief Engineer の文書から切った課題か」の決まり。
// 理由ごとの当たりと、指していない書き方（番号や branch の続き・別の repo の #n・&#n;）を固定する。
func TestDesignCut(t *testing.T) {
	const repo = "github.com/example/sample-site"
	doc := DesignDoc{ID: "S-0005", Repo: repo, Branch: "andon/S-0005-design", PR: "https://github.com/example/sample-site/pull/77"}
	parents := map[string]string{"S-0004": "S-0005", "S-0003": "S-0004", "S-0007": "S-0008", "S-0008": "S-0007", "S-0006": "S-4"}
	cases := []struct {
		name  string
		raw   Issue
		brief string
		want  string
	}{
		{"parent", Issue{"repo": repo, "parent": "S-0005"}, "", "parent が S-0005"},
		{"孫", Issue{"repo": repo, "parent": "S-0003"}, "", "parent をたどると S-0005 に着く"},
		{"parent の輪", Issue{"repo": repo, "parent": "S-0007"}, "", ""},
		{"after の並び", Issue{"repo": repo, "after": []any{"S-0001", "S-0005"}}, "", "after に S-0005 がある"},
		{"after の文字列", Issue{"repo": repo, "after": "S-0005"}, "", "after に S-0005 がある"},
		{"同じ repo の #n", Issue{"repo": repo}, "ADR は #77 で", "文書の PR"},
		{"同じ repo の PR n", Issue{"repo": repo}, "PR 77 を読む", "文書の PR"},
		{"別の repo の #n", Issue{"repo": "github.com/example/other"}, "#77", ""},
		{"別の repo の owner/repo#n", Issue{"repo": "github.com/example/other"}, "example/sample-site#77", "文書の PR"},
		{"links の URL", Issue{"repo": repo, "links": []any{"https://github.com/example/sample-site/pull/77"}}, "", "文書の PR"},
		{"links の文字列", Issue{"repo": repo, "links": "x,example/sample-site/pull/77"}, "", "文書の PR"},
		{"番号の続き", Issue{"repo": repo}, "#770 と #77a と &#77;", ""},
		{"branch", Issue{"repo": repo}, "andon/S-0005-design を読む", "文書の branch"},
		{"branch の続き", Issue{"repo": repo}, "andon/S-0005-design-x と x-andon/S-0005-design", ""},
		{"関係の無い課題", Issue{"repo": repo, "parent": "S-0001"}, "", ""},
		// 手で書いた正規でない id（S-5・S-05）も kanban の形に揃えて照らす
		{"正規でない parent", Issue{"repo": repo, "parent": "S-5"}, "", "parent が S-0005"},
		{"正規でない parent の孫", Issue{"repo": repo, "parent": "S-6"}, "", "parent をたどると S-0005 に着く"},
		{"正規でない after の並び", Issue{"repo": repo, "after": []any{"S-1", "S-05"}}, "", "after に S-0005 がある"},
		{"正規でない after の文字列", Issue{"repo": repo, "after": "S-5"}, "", "after に S-0005 がある"},
		{"正規でない id の別の課題", Issue{"repo": repo, "parent": "S-50", "after": []any{"S-55"}}, "", ""},
		// 接頭辞の大文字と小文字は揃えない（kanban の CLI の CanonID も揃えず、s-0005 を S-0005 と別の課題と読む）
		{"小文字の接頭辞は別の課題", Issue{"repo": repo, "parent": "s-5", "after": []any{"s-0005"}}, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := DesignCut("S-0002", c.raw, c.brief, parents, doc)
			if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
				t.Fatalf("DesignCut = %q（%q のはず）", got, c.want)
			}
		})
	}
	if got := DesignCut("S-0005", Issue{"parent": "S-0005"}, "", parents, doc); got != "" {
		t.Errorf("自分自身を切った課題と見た: %q", got)
	}
	if got := DesignCut("S-5", Issue{"parent": "S-5"}, "", parents, doc); got != "" {
		t.Errorf("正規でない id の自分自身を切った課題と見た: %q", got)
	}
	if got := DesignCut("S-0002", Issue{"parent": "S-5"}, "", parents, DesignDoc{ID: "S-5"}); got != "parent が S-0005" {
		t.Errorf("正規でない id の Chief Engineer の課題を照らせない: %q", got)
	}
	if got := DesignCut("S-0002", Issue{"parent": ""}, "", parents, DesignDoc{}); got != "" {
		t.Errorf("id の無い Chief Engineer の課題に当てた: %q", got)
	}
}

package skills

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Skill is a workspace-local Cursor skill discovered under .cursor/skills.
type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// List returns skills under workDir/.cursor/skills/*/SKILL.md.
// workDir must be an absolute path.
func List(workDir string) ([]Skill, error) {
	if workDir == "" || !filepath.IsAbs(workDir) {
		return nil, fmt.Errorf("work_dir must be an absolute path")
	}
	root := filepath.Clean(workDir)
	skillsDir := filepath.Join(root, ".cursor", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Skill{}, nil
		}
		return nil, fmt.Errorf("read skills dir: %w", err)
	}

	out := make([]Skill, 0, len(entries))
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		name := ent.Name()
		mdPath := filepath.Join(skillsDir, name, "SKILL.md")
		desc, err := readDescription(mdPath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		out = append(out, Skill{Name: name, Description: desc})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func readDescription(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	inFront := false
	sawStart := false
	var heading string
	for sc.Scan() {
		line := sc.Text()
		trim := strings.TrimSpace(line)
		if !sawStart {
			if trim == "---" {
				sawStart = true
				inFront = true
				continue
			}
			sawStart = true
		}
		if inFront {
			if trim == "---" {
				inFront = false
				continue
			}
			if strings.HasPrefix(trim, "description:") {
				rest := strings.TrimSpace(strings.TrimPrefix(trim, "description:"))
				if rest == ">" || rest == ">-" || rest == "|" || rest == "|-" {
					var b strings.Builder
					for sc.Scan() {
						cont := sc.Text()
						if cont == "" || (!strings.HasPrefix(cont, " ") && !strings.HasPrefix(cont, "\t")) {
							// Pushed back conceptually: treat non-indented as end.
							if desc := strings.TrimSpace(b.String()); desc != "" {
								return desc, nil
							}
							trim = strings.TrimSpace(cont)
							break
						}
						if b.Len() > 0 {
							b.WriteByte(' ')
						}
						b.WriteString(strings.TrimSpace(cont))
					}
					if desc := strings.TrimSpace(b.String()); desc != "" {
						return desc, nil
					}
					continue
				}
				return strings.Trim(rest, `"'`), nil
			}
			continue
		}
		if heading == "" && strings.HasPrefix(trim, "# ") {
			heading = strings.TrimSpace(strings.TrimPrefix(trim, "# "))
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return heading, nil
}

// release erzeugt ein Release: Version aus Conventional Commits seit dem letzten Tag,
// Tag mit Release-Notes, Push, Freigabe des Release-Workflows und Warten auf das Ergebnis.
//
//	make release       # bzw. go run ./cmd/release
//	make release-dry   # nur anzeigen, was passieren würde
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const repo = "Rasalas/stundenzettel"

func main() {
	dry := flag.Bool("dry", false, "nur anzeigen, nichts ändern")
	yes := flag.Bool("yes", false, "ohne Rückfrage")
	noApprove := flag.Bool("no-approve", false, "Deployment nicht freigeben, nur Tag pushen")
	flag.Parse()
	if err := run(*dry, *yes, !*noApprove); err != nil {
		fmt.Fprintln(os.Stderr, "Abbruch:", err)
		os.Exit(1)
	}
}

func run(dry, yes, approve bool) error {
	if out, _ := git("status", "--porcelain"); out != "" {
		return errors.New("es gibt nicht committete Änderungen")
	}
	if branch, _ := git("rev-parse", "--abbrev-ref", "HEAD"); branch != "main" {
		return fmt.Errorf("Releases nur von main, aktuell %s", branch)
	}
	if _, err := git("fetch", "--quiet", "--tags", "origin"); err != nil {
		return err
	}
	if behind, _ := git("rev-list", "--count", "HEAD..origin/main"); behind != "0" {
		return errors.New("main ist hinter origin/main, erst pullen")
	}

	lastTag, err := git("describe", "--tags", "--abbrev=0", "--match", "v*.*.*")
	if err != nil {
		lastTag = "v0.0.0"
	}
	last, err := ParseVersion(lastTag)
	if err != nil {
		return err
	}
	rangeSpec := "HEAD"
	if lastTag != "v0.0.0" {
		rangeSpec = lastTag + "..HEAD"
	}
	log, err := git("log", rangeSpec, "--format=%H%x1f%s%x1f%b%x1e")
	if err != nil {
		return err
	}
	var commits []Commit
	for _, rec := range strings.Split(log, "\x1e") {
		f := strings.Split(strings.TrimSpace(rec), "\x1f")
		if len(f) >= 2 {
			c := Commit{Hash: f[0], Subject: f[1]}
			if len(f) > 2 {
				c.Body = f[2]
			}
			commits = append(commits, c)
		}
	}

	next, notes, ignored, ok := Plan(last, commits)
	fmt.Printf("Letzte Version: %s, %d Commits seither\n", lastTag, len(commits))
	for _, s := range ignored {
		fmt.Printf("  ohne Conventional-Commit-Format, nicht berücksichtigt: %s\n", s)
	}
	if !ok {
		return errors.New("keine Commits mit feat, fix, perf oder Breaking Change seit " + lastTag)
	}
	fmt.Printf("\nNächste Version: %s\n\n%s\n\n", next, notes)
	if dry {
		fmt.Println("Probelauf, nichts geändert.")
		return nil
	}
	if !yes && !confirm(fmt.Sprintf("%s taggen, pushen und veröffentlichen?", next)) {
		return errors.New("abgebrochen")
	}

	if ahead, _ := git("rev-list", "--count", "origin/main..HEAD"); ahead != "0" {
		if _, err := git("push", "--quiet", "origin", "main"); err != nil {
			return err
		}
	}
	if _, err := git("tag", "-a", next.String(), "-m", next.String()+"\n\n"+notes); err != nil {
		return err
	}
	if _, err := git("push", "--quiet", "origin", next.String()); err != nil {
		return err
	}
	fmt.Println("Tag gepusht:", next)

	runID, err := waitForRun(next.String())
	if err != nil {
		return err
	}
	fmt.Printf("Release-Workflow: https://github.com/%s/actions/runs/%d\n", repo, runID)
	if approve {
		if err := approveRun(runID); err != nil {
			return err
		}
		fmt.Println("Deployment freigegeben, warte auf den Build …")
	} else {
		fmt.Println("Freigabe bitte unter dem Link oben erteilen.")
		return nil
	}
	if err := waitForCompletion(runID); err != nil {
		return err
	}
	fmt.Printf("Veröffentlicht: https://github.com/%s/releases/tag/%s\n", repo, next)
	return nil
}

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func gh(args ...string) ([]byte, error) {
	out, err := exec.Command("gh", args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("gh %s: %s", strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	return out, nil
}

func confirm(q string) bool {
	fmt.Print(q + " [j/N] ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "j" || a == "ja" || a == "y"
}

func waitForRun(tag string) (int64, error) {
	for i := 0; i < 40; i++ {
		out, err := gh("run", "list", "--repo", repo, "--workflow", "release.yml", "--branch", tag, "--limit", "1", "--json", "databaseId")
		if err == nil {
			var runs []struct {
				DatabaseID int64 `json:"databaseId"`
			}
			if json.Unmarshal(out, &runs) == nil && len(runs) > 0 {
				return runs[0].DatabaseID, nil
			}
		}
		time.Sleep(3 * time.Second)
	}
	return 0, errors.New("Release-Workflow ist nicht gestartet")
}

func approveRun(runID int64) error {
	for i := 0; i < 40; i++ {
		out, err := gh("api", fmt.Sprintf("repos/%s/actions/runs/%d/pending_deployments", repo, runID))
		if err == nil {
			var pending []struct {
				Environment struct {
					ID int64 `json:"id"`
				} `json:"environment"`
			}
			if json.Unmarshal(out, &pending) == nil && len(pending) > 0 {
				_, err := gh("api", "-X", "POST", fmt.Sprintf("repos/%s/actions/runs/%d/pending_deployments", repo, runID),
					"-F", fmt.Sprintf("environment_ids[]=%d", pending[0].Environment.ID), "-f", "state=approved", "-f", "comment=make release")
				return err
			}
		}
		time.Sleep(3 * time.Second)
	}
	return errors.New("keine Freigabe angefordert, Workflow prüfen")
}

func waitForCompletion(runID int64) error {
	for i := 0; i < 120; i++ {
		out, err := gh("run", "view", fmt.Sprint(runID), "--repo", repo, "--json", "status,conclusion")
		if err == nil {
			var r struct{ Status, Conclusion string }
			if json.Unmarshal(out, &r) == nil && r.Status == "completed" {
				if r.Conclusion != "success" {
					return fmt.Errorf("Release-Workflow endete mit %q", r.Conclusion)
				}
				return nil
			}
		}
		time.Sleep(10 * time.Second)
	}
	return errors.New("Release-Workflow läuft länger als 20 Minuten")
}

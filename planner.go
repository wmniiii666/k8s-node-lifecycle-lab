// Package main plans one maintenance step from an immutable cluster snapshot.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"

	core "k8s.io/api/core/v1"
	policy "k8s.io/api/policy/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
)

type Snapshot struct {
	Node    core.Node                    `json:"node"`
	Pods    []core.Pod                   `json:"pods"`
	Budgets []policy.PodDisruptionBudget `json:"budgets"`
}

type Decision struct {
	Node      string            `json:"node"`
	Version   string            `json:"resourceVersion"`
	Stage     string            `json:"stage"`
	Evictions []string          `json:"evictions,omitempty"`
	Blocked   map[string]string `json:"blocked,omitempty"`
}

type budget struct {
	selector labels.Selector
	stale    bool
	left     int32
}

func assess(p *core.Pod, budgets []*budget) string {
	if p.DeletionTimestamp != nil {
		return "termination pending"
	}
	if meta.GetControllerOfNoCopy(p) == nil {
		return "no owner"
	}
	for _, v := range p.Spec.Volumes {
		if v.EmptyDir != nil || v.HostPath != nil {
			return "local data"
		}
	}
	var match *budget
	for _, b := range budgets {
		if b.selector == nil {
			return "invalid selector"
		}
		if b.selector.Matches(labels.Set(p.Labels)) {
			if match != nil {
				return "overlapping budgets"
			}
			match = b
		}
	}
	if match != nil {
		if match.stale {
			return "stale budget"
		}
		if match.left <= 0 {
			return "disruption budget exhausted"
		}
		// Reserve locally so multiple Pods cannot spend the same allowance.
		match.left--
	}
	return ""
}

func Plan(s Snapshot) Decision {
	d := Decision{Node: s.Node.Name, Version: s.Node.ResourceVersion, Stage: "Cordon", Blocked: map[string]string{}}
	if s.Node.Name == "" || s.Node.ResourceVersion == "" {
		d.Stage = "Invalid"
		return d
	}
	if !s.Node.Spec.Unschedulable {
		return d
	}
	index := map[string][]*budget{}
	for _, b := range s.Budgets {
		sel, err := meta.LabelSelectorAsSelector(b.Spec.Selector)
		if err != nil {
			sel = nil
		}
		index[b.Namespace] = append(index[b.Namespace], &budget{sel, b.Status.ObservedGeneration != b.Generation, b.Status.DisruptionsAllowed})
	}
	// Sorting pointers keeps the caller's snapshot unchanged, including Pod order.
	pods := make([]*core.Pod, 0, len(s.Pods))
	for i := range s.Pods {
		p := &s.Pods[i]
		if p.Spec.NodeName != s.Node.Name || p.Status.Phase == core.PodSucceeded || p.Status.Phase == core.PodFailed {
			continue
		}
		if _, mirror := p.Annotations[core.MirrorPodAnnotationKey]; mirror {
			continue
		}
		if owner := meta.GetControllerOfNoCopy(p); owner != nil && owner.Kind == "DaemonSet" {
			continue
		}
		pods = append(pods, p)
	}
	sort.Slice(pods, func(i, j int) bool {
		if pods[i].Namespace != pods[j].Namespace {
			return pods[i].Namespace < pods[j].Namespace
		}
		return pods[i].Name < pods[j].Name
	})
	seen := map[string]bool{}
	for _, p := range pods {
		key := p.Namespace + "/" + p.Name
		if seen[key] || p.Name == "" || p.Namespace == "" {
			return Decision{Node: s.Node.Name, Stage: "Invalid"}
		}
		seen[key] = true
		if reason := assess(p, index[p.Namespace]); reason != "" {
			d.Blocked[key] = reason
		} else {
			d.Evictions = append(d.Evictions, key)
		}
	}
	switch {
	case len(d.Evictions) > 0:
		d.Stage = "Evict"
	case len(d.Blocked) > 0:
		d.Stage = "Wait"
	default:
		d.Stage = "Drained"
	}
	return d
}

func execute() error {
	path := "examples/node.json"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var s Snapshot
	if err = json.Unmarshal(raw, &s); err != nil {
		return err
	}
	if s.Pods == nil || s.Budgets == nil {
		return fmt.Errorf("pods and budgets must be explicit arrays")
	}
	d := Plan(s)
	if d.Stage == "Invalid" {
		return fmt.Errorf("snapshot missing node identity or contains ambiguous pods")
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(d)
}
func main() {
	if err := execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

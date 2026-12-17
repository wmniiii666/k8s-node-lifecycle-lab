package main

import (
	"encoding/json"
	core "k8s.io/api/core/v1"
	policy "k8s.io/api/policy/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"os"
	"testing"
)

func fixture() Snapshot {
	yes := true
	s := Snapshot{Node: core.Node{ObjectMeta: meta.ObjectMeta{Name: "worker", ResourceVersion: "7"}}}
	for _, name := range []string{"one", "two"} {
		s.Pods = append(s.Pods, core.Pod{ObjectMeta: meta.ObjectMeta{Name: name, Namespace: "lab", Labels: map[string]string{"app": "model"}, OwnerReferences: []meta.OwnerReference{{Kind: "ReplicaSet", Controller: &yes}}}, Spec: core.PodSpec{NodeName: "worker"}, Status: core.PodStatus{Phase: core.PodRunning}})
	}
	s.Budgets = []policy.PodDisruptionBudget{{ObjectMeta: meta.ObjectMeta{Name: "serving", Namespace: "lab", Generation: 3}, Spec: policy.PodDisruptionBudgetSpec{Selector: &meta.LabelSelector{MatchLabels: map[string]string{"app": "model"}}}, Status: policy.PodDisruptionBudgetStatus{ObservedGeneration: 3, DisruptionsAllowed: 1}}}
	return s
}
func TestStages(t *testing.T) {
	s := fixture()
	if Plan(s).Stage != "Cordon" {
		t.Fatal("cordon first")
	}
	s.Node.Spec.Unschedulable = true
	p := Plan(s)
	if p.Stage != "Evict" || len(p.Evictions) != 1 || len(p.Blocked) != 1 {
		t.Fatal(p)
	}
	if Plan(s).Evictions[0] != p.Evictions[0] {
		t.Fatal("not deterministic")
	}
	s.Pods = s.Pods[1:]
	s.Budgets[0].Status.DisruptionsAllowed = 0
	if Plan(s).Stage != "Wait" {
		t.Fatal("budget exhausted")
	}
	s.Pods = nil
	if Plan(s).Stage != "Drained" {
		t.Fatal("empty node")
	}
}
func TestConservative(t *testing.T) {
	for _, change := range []func(*Snapshot){
		func(s *Snapshot) { s.Budgets[0].Status.ObservedGeneration = 2 },
		func(s *Snapshot) { s.Budgets = append(s.Budgets, s.Budgets[0]) },
		func(s *Snapshot) { s.Pods[0].OwnerReferences = nil },
		func(s *Snapshot) {
			s.Pods[0].Spec.Volumes = []core.Volume{{VolumeSource: core.VolumeSource{EmptyDir: &core.EmptyDirVolumeSource{}}}}
		},
		func(s *Snapshot) { s.Pods[0].DeletionTimestamp = &meta.Time{} },
		func(s *Snapshot) {
			s.Budgets[0].Spec.Selector.MatchExpressions = []meta.LabelSelectorRequirement{{Key: "x", Operator: "Invalid"}}
		},
	} {
		s := fixture()
		s.Node.Spec.Unschedulable = true
		s.Pods = s.Pods[:1]
		change(&s)
		if p := Plan(s); p.Stage != "Wait" || len(p.Evictions) != 0 {
			t.Fatal(p)
		}
	}
}
func TestScope(t *testing.T) {
	s := fixture()
	s.Node.Spec.Unschedulable = true
	s.Budgets[0].Namespace = "other"
	if len(Plan(s).Evictions) != 2 {
		t.Fatal("namespace leak")
	}
	s.Pods[0].Spec.NodeName = "other"
	s.Pods[1].OwnerReferences[0].Kind = "DaemonSet"
	if Plan(s).Stage != "Drained" {
		t.Fatal("ignore other nodes and daemonsets")
	}
}
func TestExample(t *testing.T) {
	b, err := os.ReadFile("examples/node.json")
	var s Snapshot
	if err != nil || json.Unmarshal(b, &s) != nil || len(Plan(s).Evictions) != 1 {
		t.Fatal("fixture")
	}
}
func TestRetention(t *testing.T) {
	snapshots := []Backup{{"d", "old", 1, false}, {"d", "pinned", 2, true}, {"d", "current", 3, false}, {"e", "only", 1, false}}
	got, err := Candidates(snapshots, 1, 3)
	if err != nil || len(got) != 1 || got[0] != "old" {
		t.Fatal(got, err)
	}
	if _, err = Candidates(snapshots, 0, 3); err == nil {
		t.Fatal("unsafe keep")
	}
}

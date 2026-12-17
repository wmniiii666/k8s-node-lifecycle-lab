package main

import (
	"fmt"
	"reflect"
	"testing"

	core "k8s.io/api/core/v1"
	policy "k8s.io/api/policy/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func workload(n int) Snapshot {
	s := fixture()
	s.Node.Spec.Unschedulable = true
	pod, pdb := s.Pods[0], s.Budgets[0]
	s.Pods = make([]core.Pod, 0, n)
	s.Budgets = make([]policy.PodDisruptionBudget, 0, n/2)
	for i := 0; i < n; i++ {
		pod.Namespace = fmt.Sprintf("ns-%04d", i/2)
		pod.Name = fmt.Sprintf("replica-%d", i%2)
		s.Pods = append(s.Pods, pod)
		if i%2 == 0 {
			pdb.Namespace = pod.Namespace
			s.Budgets = append(s.Budgets, pdb)
		}
	}
	return s
}

// Slow reference implementation for this workload, one selector per namespace.
// Both variants include selector conversion, lookup and result construction.
func scan(s Snapshot) Decision {
	d := Decision{Node: s.Node.Name, Version: s.Node.ResourceVersion, Stage: "Evict", Blocked: map[string]string{}}
	bs := make([]*budget, len(s.Budgets))
	for i, b := range s.Budgets {
		sel, _ := meta.LabelSelectorAsSelector(b.Spec.Selector)
		bs[i] = &budget{sel, false, b.Status.DisruptionsAllowed}
	}
	for i := range s.Pods {
		p := &s.Pods[i]
		key := p.Namespace + "/" + p.Name
		var matching []*budget
		for j := range s.Budgets {
			if s.Budgets[j].Namespace == p.Namespace {
				matching = append(matching, bs[j])
			}
		}
		if reason := assess(p, matching); reason != "" {
			d.Blocked[key] = reason
		} else {
			d.Evictions = append(d.Evictions, key)
		}
	}
	return d
}
func TestAgreement(t *testing.T) {
	for _, n := range []int{20, 200, 2000} {
		s := workload(n)
		if !reflect.DeepEqual(Plan(s), scan(s)) {
			t.Fatalf("plans differ for %d pods", n)
		}
	}
}
func BenchmarkPlanner(b *testing.B) {
	for _, n := range []int{20, 200, 2000} {
		s := workload(n)
		for _, v := range []struct {
			name string
			fn   func(Snapshot) Decision
		}{{"scan", scan}, {"indexed", Plan}} {
			b.Run(fmt.Sprintf("%s/%d", v.name, n), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if len(v.fn(s).Evictions) != n/2 {
						b.Fatal("count")
					}
				}
			})
		}
	}
}

package search

import "testing"

func TestCharBigramCosine(t *testing.T) {
	a := charBigramVec("docker wayland")
	b := charBigramVec("docker on wayland")
	c := charBigramVec("完全无关内容")
	if cosine(a, b) <= cosine(a, c) {
		t.Fatalf("related text should score higher: ab=%v ac=%v", cosine(a, b), cosine(a, c))
	}
	if cosine(a, a) < 0.99 {
		t.Fatalf("self cosine want ~1 got %v", cosine(a, a))
	}
}

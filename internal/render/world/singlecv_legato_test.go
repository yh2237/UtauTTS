package world

import "testing"

func TestSingleCVLegatoAnchorsSkipTheVowelOnset(t *testing.T) {
	anchors := singleCVLegatoAnchors(100, 60, 200, 900)
	if len(anchors) != 3 {
		t.Fatalf("anchors = %+v", anchors)
	}
	if anchors[0].TargetMS != 0 || anchors[0].SourceMS != 100+singleCVLegatoSkipMS {
		t.Fatalf("unit head does not start in the stable vowel: %+v", anchors[0])
	}
	for i := 1; i < len(anchors); i++ {
		if anchors[i].SourceMS <= anchors[i-1].SourceMS || anchors[i].TargetMS <= anchors[i-1].TargetMS {
			t.Fatalf("anchors are not increasing: %+v", anchors)
		}
	}
	if anchors[2].SourceMS > 900 || anchors[2].TargetMS != 200 {
		t.Fatalf("last anchor = %+v", anchors[2])
	}
	if singleCVLegatoAnchors(100, 60, 200, 150) != nil {
		t.Fatal("anchors were returned for a source too short to skip the onset")
	}
}

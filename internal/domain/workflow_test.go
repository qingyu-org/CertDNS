package domain

import "testing"

func TestAsBizApplyDnsPropagationWaitDefault(t *testing.T) {
	tests := []struct {
		name string
		cfg  WorkflowNodeConfig
		want int
	}{
		{name: "missing", cfg: WorkflowNodeConfig{}, want: DefaultDnsPropagationWaitSeconds},
		{name: "nil", cfg: WorkflowNodeConfig{"dnsPropagationWait": nil}, want: DefaultDnsPropagationWaitSeconds},
		{name: "blank string", cfg: WorkflowNodeConfig{"dnsPropagationWait": "  "}, want: DefaultDnsPropagationWaitSeconds},
		{name: "explicit zero", cfg: WorkflowNodeConfig{"dnsPropagationWait": 0}, want: 0},
		{name: "explicit zero string", cfg: WorkflowNodeConfig{"dnsPropagationWait": "0"}, want: 0},
		{name: "custom number", cfg: WorkflowNodeConfig{"dnsPropagationWait": 30}, want: 30},
		{name: "custom float", cfg: WorkflowNodeConfig{"dnsPropagationWait": float64(45)}, want: 45},
		{name: "custom string", cfg: WorkflowNodeConfig{"dnsPropagationWait": "90"}, want: 90},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.cfg.AsBizApply().DnsPropagationWait
			if got != tt.want {
				t.Fatalf("DnsPropagationWait = %d, want %d", got, tt.want)
			}
		})
	}
}

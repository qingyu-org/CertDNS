package workflow

import (
	"sync"

	"qingyu-certdns/internal/repository"
)

var (
	thisSvc     *WorkflowService
	thisSvcOnce sync.Once
)

func thisSvcInst() *WorkflowService {
	thisSvcOnce.Do(func() {
		thisSvc = NewWorkflowService(
			repository.NewWorkflowRepository(),
			repository.NewWorkflowRunRepository(),
		)
	})
	return thisSvc
}

package refspeech

import (
	"fmt"
	"path/filepath"
	"strings"

	idxservice "github.com/yh2237/UtauIDX/service"
	"github.com/yh2237/UtauIDX/speechpool"
)

type IndexInfo = idxservice.IndexInfo

func ListIndexes(dir string) ([]IndexInfo, error) { return idxservice.ListIndexes(dir) }

func (s *Service) PrepareStatus(root, color string, entries []speechpool.Entry, world string, tone ...string) IndexStatus {
	idxsvc, err := s.indexService(world)
	if err != nil {
		return IndexStatus{State: IndexFailed, Error: err.Error()}
	}
	job := idxsvc.Prepare(indexSpec(root, color, entries, tone))
	return statusFromJob(job)
}

func DeleteIndex(dir, name string) (bool, error) {
	if err := idxservice.ValidateIndexName(name); err != nil {
		return false, err
	}
	if strings.ContainsAny(name, `/\:`) {
		return false, fmt.Errorf("invalid reference index name %q", name)
	}
	sharedMu.Lock()
	services := make([]*Service, 0, len(sharedServices))
	for _, service := range sharedServices {
		if filepath.Clean(service.cacheDir) == filepath.Clean(dir) {
			services = append(services, service)
		}
	}
	sharedMu.Unlock()
	var deleted bool
	for _, service := range services {
		service.mu.Lock()
		indexes := make([]*idxservice.Service, 0, len(service.idxServices))
		for _, idxsvc := range service.idxServices {
			indexes = append(indexes, idxsvc)
		}
		service.mu.Unlock()
		for _, idxsvc := range indexes {
			removed, err := idxsvc.DeleteIndex(name)
			if err != nil {
				return deleted, err
			}
			deleted = deleted || removed
		}
	}
	if deleted {
		return true, nil
	}
	return idxservice.RemoveIndexFile(dir, name)
}

package report

import (
	"encoding/json"
	"fmt"

	"github.com/thomas-vilte/baqueano/internal/apierr"
)

// JSON renders a report prepared by Verify, Count and ResolveSources.
// It preserves computed counts and returns indented JSON ending in a newline.
func JSON(r *Report) ([]byte, error) {
	if _, err := renderSources(r); err != nil {
		return nil, err
	}

	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, fmt.Errorf(
			"report: encode JSON: %w: %w",
			apierr.ErrBadRequest, err,
		)
	}
	return append(data, '\n'), nil
}

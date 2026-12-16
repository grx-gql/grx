package http

import (
	"encoding/json"
	"io"
	nethttp "net/http"

	"github.com/grx-gql/grx/core"
)

func writeIncrementalV17(w nethttp.ResponseWriter, r *nethttp.Request, executor core.IncrementalV17Executor, req core.Request) {
	started := false
	initial := func(response core.InitialV17) error {
		body, err := json.Marshal(response)
		if err != nil {
			nethttp.Error(w, "failed to encode incremental response", nethttp.StatusInternalServerError)
			return err
		}
		if err := r.Context().Err(); err != nil {
			return err
		}
		status := responseStatus(core.MediaTypeGraphQLResponse, core.Response{Data: response.Data, Errors: response.Errors})
		w.Header().Set("Content-Type", `multipart/mixed; boundary="`+incrementalBoundary+`"; incrementalSpec=v0.2`)
		w.WriteHeader(status)
		started = true
		return writeMultipartPart(w, body)
	}
	subsequent := func(frame core.SubsequentV17) error {
		body, err := json.Marshal(frame)
		if err != nil {
			return err
		}
		if err := r.Context().Err(); err != nil {
			return err
		}
		return writeMultipartPart(w, body)
	}
	if err := executor.ExecuteIncrementalV17(r.Context(), req, initial, subsequent); err != nil || !started || r.Context().Err() != nil {
		return
	}
	if _, err := io.WriteString(w, "\r\n--"+incrementalBoundary+"--\r\n"); err != nil {
		return
	}
	_ = flushMultipart(w)
}

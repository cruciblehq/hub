package server

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/cruciblehq/spec/registry"
	"github.com/cruciblehq/utils-go/httpx"
)

// Lists one page of the releases of a resource.
//
// The cursor and limit query parameters select the page. Releases are ordered
// by creation time, then by version. A page that is not valid fails with a
// bad request. Fails if the namespace or resource does not exist.
func (h *Handler) listReleases(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	resource := r.PathValue(registry.ParamResource)
	page, err := parsePage(r)
	if err != nil {
		h.fail(w, r, registry.ErrorCodeBadRequest, err.Error(), http.StatusBadRequest)
		return
	}
	list, err := h.registry.ListReleases(r.Context(), namespace, resource, page)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	httpx.Write(w, registry.MediaTypeReleaseList, registry.BodyFormat, http.StatusOK, list)
}

// Retrieves release metadata.
//
// Returns the complete release including archive details. Returns an error if
// the namespace, resource, or release does not exist.
func (h *Handler) readRelease(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	resource := r.PathValue(registry.ParamResource)
	version := r.PathValue(registry.ParamVersion)
	rel, err := h.registry.ReadRelease(r.Context(), namespace, resource, version)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	httpx.Write(w, registry.MediaTypeRelease, registry.BodyFormat, http.StatusOK, rel)
}

// Makes a private release public.
//
// The request has no body. This cannot be undone. Returns an error if the
// release does not exist, is already public, or cannot be made public.
func (h *Handler) makeReleasePublic(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	resource := r.PathValue(registry.ParamResource)
	version := r.PathValue(registry.ParamVersion)
	rel, err := h.registry.MakeReleasePublic(r.Context(), namespace, resource, version)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	httpx.Write(w, registry.MediaTypeRelease, registry.BodyFormat, http.StatusOK, rel)
}

// Permanently removes a release.
//
// A public release cannot be removed. Removing a release that does not exist
// fails.
func (h *Handler) removeRelease(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	resource := r.PathValue(registry.ParamResource)
	version := r.PathValue(registry.ParamVersion)
	if err := h.registry.RemoveRelease(r.Context(), namespace, resource, version); err != nil {
		h.failWithError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Creates the release the path names from the multipart body.
//
// The body has a [registry.ReleaseInfo] message part, then the archive as a
// data part with media type [registry.MediaTypeArchive]. The release is
// created private, with the archive as its one build. Answers 201 with the
// release and its path in the Location header. Fails if the resource has a
// release with this version, even with the same archive. A body larger than
// the archive size limit of the handler fails with 413 and
// [registry.ErrorCodeArchiveTooLarge]. A failed creation records nothing.
func (h *Handler) createRelease(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	resource := r.PathValue(registry.ParamResource)
	version := r.PathValue(registry.ParamVersion)
	body := http.MaxBytesReader(w, r.Body, h.maxArchiveSize)
	tooLarge := fmt.Sprintf(errMsgArchiveTooLarge, h.maxArchiveSize)
	var maxErr *http.MaxBytesError

	var info registry.ReleaseInfo
	archive, err := httpx.ReadMultipart(r.Header.Get(httpx.HeaderContentType), body, registry.MediaTypeReleaseInfo, registry.BodyFormat, &info, registry.MediaTypeArchive)
	if errors.As(err, &maxErr) {
		h.fail(w, r, registry.ErrorCodeArchiveTooLarge, tooLarge, http.StatusRequestEntityTooLarge)
		return
	}
	if err != nil {
		h.fail(w, r, registry.ErrorCodeBadRequest, err.Error(), http.StatusBadRequest)
		return
	}
	if err := info.Validate(); err != nil {
		h.fail(w, r, registry.ErrorCodeBadRequest, err.Error(), http.StatusBadRequest)
		return
	}

	rel, err := h.registry.CreateRelease(r.Context(), namespace, resource, version, info, archive)
	if errors.As(err, &maxErr) {
		h.fail(w, r, registry.ErrorCodeArchiveTooLarge, tooLarge, http.StatusRequestEntityTooLarge)
		return
	}
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	w.Header().Set(httpx.HeaderLocation, registry.ReleasePath(namespace, resource, rel.Version))
	httpx.Write(w, registry.MediaTypeRelease, registry.BodyFormat, http.StatusCreated, rel)
}

// Downloads the archive of a release.
//
// Streams the compressed archive of the release at the specified version,
// with its size and a file name for the download. Returns an error if the
// release does not exist. A failure while streaming is only logged, because
// the status is already sent.
func (h *Handler) downloadArchive(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue(registry.ParamNamespace)
	resource := r.PathValue(registry.ParamResource)
	version := r.PathValue(registry.ParamVersion)

	rel, err := h.registry.ReadRelease(r.Context(), namespace, resource, version)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	archive, err := h.registry.DownloadArchive(r.Context(), namespace, resource, version)
	if err != nil {
		h.failWithError(w, r, err)
		return
	}
	defer archive.Close()

	filename := fmt.Sprintf("%s-%s.tar.zst", resource, rel.Version)
	w.Header().Set(httpx.HeaderContentType, registry.MediaTypeArchive.String())
	w.Header().Set(httpx.HeaderContentLength, strconv.FormatInt(rel.Size, 10))
	w.Header().Set(httpx.HeaderContentDisposition, mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	if _, err := io.Copy(w, archive); err != nil {
		h.logger.Error("archive download failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}
}

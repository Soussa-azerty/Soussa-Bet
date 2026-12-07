# The soussabet image (plan Task 2.5): one static binary on distroless, non-root. Build from backend/:
#   docker build --build-arg GIT_SHA=$(git rev-parse --short HEAD) -t soussabet-api .
# Base images pinned by tag and digest (backend/TOOLS.md); dependabot proposes updates.
FROM golang:1.27.4-trixie@sha256:430985542100b871e108ccc00e8dcc5eef08ca14ee5825e98ebf563d8ffec4ee AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG GIT_SHA=dev
RUN CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X soussabet/backend/internal/buildinfo.Version=${GIT_SHA}" \
      -o /out/soussabet ./cmd/soussabet

FROM gcr.io/distroless/static-debian13:nonroot@sha256:18f4cc26c9ffa7f20a359298be7deadac5c607c8e03a02b8119f1a5fc2f82c99
COPY --from=build /out/soussabet /soussabet
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=4s --start-period=10s --retries=3 CMD ["/soussabet", "health"]
ENTRYPOINT ["/soussabet"]
CMD ["api"]

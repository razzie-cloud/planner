FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/planner ./cmd/planner

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/planner /usr/local/bin/planner
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/licenses/planner/
COPY licenses/ /usr/share/licenses/planner/licenses/
USER 10001:10001
ENV SERVICE_PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s CMD ["/usr/local/bin/planner", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/planner"]

# Build a static binary, then run it on a minimal image (with CA certificates
# for HTTPS calls to OpenAI and Tavily). Keys come from environment variables.
FROM mirror.gcr.io/library/golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /kestrel ./cmd/kestrel

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /kestrel /kestrel
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/kestrel", "serve"]

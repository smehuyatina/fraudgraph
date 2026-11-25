FROM node:24-bookworm-slim AS web
WORKDIR /project/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
COPY datasets/ /project/datasets/
RUN npm run build

FROM golang:1.27.4-bookworm AS go-build
WORKDIR /project/backend
COPY backend/go.* ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /fraudgraph ./cmd/fraudgraph

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=go-build /fraudgraph /usr/local/bin/fraudgraph
COPY --from=web /project/frontend/dist /srv/fraudgraph
COPY datasets/model-evaluation.json /srv/fraudgraph/model-evaluation.json
ENV FG_WEB_ROOT=/srv/fraudgraph FG_MODEL_REPORT=/srv/fraudgraph/model-evaluation.json
USER 65532:65532
EXPOSE 8080 9090 9091/udp
ENTRYPOINT ["fraudgraph"]

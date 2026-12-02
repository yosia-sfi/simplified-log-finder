# Image with the Go service and the built SPA. Build context is the repository root.
FROM node:22-alpine AS web
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/finder ./cmd/finder

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/finder /finder
COPY --from=web /web/dist /static
ENV FINDER_STATIC_DIR=/static
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/finder"]
CMD ["serve"]

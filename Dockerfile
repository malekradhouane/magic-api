# syntax=docker/dockerfile:1.4

# STEP 1 -> Build stage.
FROM golang:1.26.12-alpine AS builder
WORKDIR /project

RUN apk add --no-cache make git

# Pre-download dependencies for the main module
COPY go.mod go.sum ./
RUN go mod download

# Pre-download dependencies for the storeinit submodule
COPY cmd/_storeinit/go.mod cmd/_storeinit/go.sum ./cmd/_storeinit/
RUN cd cmd/_storeinit && go mod download

COPY . .
RUN make

FROM node:22-alpine AS photos
WORKDIR /photos
COPY tools/product-images/package*.json ./
RUN npm ci --omit=dev --no-audit
COPY tools/product-images/*.cjs ./
RUN node --test resize.test.cjs

# STEP 2 -> Create production image.
FROM node:22-alpine AS production
COPY --from=photos /photos /opt/photos
ENV PRODUCT_IMAGE_SCRIPT=/opt/photos/resize.cjs

WORKDIR /opt/magic/magic-api

RUN mkdir -p config bin _storeinit migrations

# Copy all binaries.
COPY --from=builder \
    /project/bin \
    bin


COPY --from=builder \
    /project/config/magic.yaml \
    /project/config/rbac_model.conf \
    /project/cmd/_storeinit/config.yaml \
    config/


COPY --from=builder \
    /project/migrations \
    /migrations

# Run the binary.
ENTRYPOINT ["bin/magic"]
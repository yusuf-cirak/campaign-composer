# Built from the repository root, because the tests read the API examples in backend/internal/contract:
#   docker build -f web/Dockerfile [--target test] .
FROM node:24-slim AS deps
WORKDIR /app/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund

FROM deps AS source
COPY web/ ./

FROM source AS test
COPY backend/internal/contract/testdata /app/backend/internal/contract/testdata
CMD ["npm", "test"]

FROM source AS build
RUN npm run build

FROM nginx:1.31-alpine
COPY web/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/web/dist /usr/share/nginx/html
EXPOSE 80

# Static preview of the last synced Hugo build (shared volume with the API).
FROM nginx:1.27-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
RUN printf '%s\n' \
  '<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Site preview</title></head>' \
  '<body><h1>No preview yet</h1><p>Run <code>POST /api/v1/build</code>, then refresh.</p></body></html>' \
  > /usr/share/nginx/html/index.html
EXPOSE 80

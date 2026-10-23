package deploy

import (
	"fmt"
	"os"
	"path/filepath"
)

const minimalDockerfile = `FROM node:22-alpine
WORKDIR /app
RUN apk add --no-cache wget
COPY package*.json ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi
COPY . .
RUN npm run build
EXPOSE 3000
HEALTHCHECK --interval=2s --timeout=3s --retries=10 --start-period=5s CMD wget -qO- http://127.0.0.1:3000/ || exit 1
CMD ["npm", "start"]
`

// EnsureDockerfile writes a minimal Next.js Dockerfile when workDir has none.
func EnsureDockerfile(workDir string) (path string, created bool, err error) {
	path = filepath.Join(workDir, "Dockerfile")
	if _, statErr := os.Stat(path); statErr == nil {
		return path, false, nil
	} else if !os.IsNotExist(statErr) {
		return "", false, fmt.Errorf("deploy: stat dockerfile: %w", statErr)
	}

	if err := os.WriteFile(path, []byte(minimalDockerfile), 0o644); err != nil {
		return "", false, fmt.Errorf("deploy: write dockerfile: %w", err)
	}
	return path, true, nil
}

func imageTagFor(projectID string) string {
	return fmt.Sprintf("shipyard/%s:latest", projectID)
}

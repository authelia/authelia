// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";
import checkerPlugin from "vite-plugin-checker";
import istanbul from "vite-plugin-istanbul";
import svgr from "vite-plugin-svgr";

export default defineConfig(({ mode }) => {
    const env = loadEnv(mode, ".");
    const allowedHosts = env.VITE_ALLOWED_HOSTS ? env.VITE_ALLOWED_HOSTS.split(",") : [];
    const isCoverage = env.VITE_COVERAGE === "true";
    const sourcemap = isCoverage ? "inline" : undefined;

    const istanbulPlugin = isCoverage
        ? istanbul({
              checkProd: false,
              exclude: ["node_modules"],
              extension: [".js", ".jsx", ".ts", ".tsx"],
              forceBuildInstrument: true,
              include: "src/*",
              requireEnv: true,
          })
        : undefined;

    return {
        base: "./",
        build: {
            assetsDir: "static",
            emptyOutDir: true,
            outDir: "../internal/server/public_html",
            rolldownOptions: {
                output: {
                    assetFileNames: (assetInfo) => {
                        if (assetInfo.names.some((name) => name.endsWith(".css"))) {
                            return "static/css/[name].[hash].[ext]";
                        }

                        return "static/media/[name].[hash].[ext]";
                    },
                    chunkFileNames: (chunkInfo) => {
                        if (chunkInfo.name === "index") {
                            return `static/js/[name].[hash].js`;
                        } else if (chunkInfo.moduleIds.some((id) => id.includes("/src/routes/"))) {
                            // Route chunks are named after their files, and the backend embeds the assets with
                            // go:embed, which skips names starting with "_" such as "_login" or the "$" splat route.
                            return `static/js/routes.[name].[hash].js`;
                        } else {
                            if (chunkInfo.moduleIds.length === 0) {
                                return `static/js/[name].[hash].js`;
                            }

                            const last = chunkInfo.moduleIds.at(-1);

                            if (last) {
                                const regexp = /authelia\/web\/src\/([a-zA-Z]+)\/([a-zA-Z]+)/;
                                const match = regexp.exec(last);

                                if (match) {
                                    if (match[2] === "LoginPortal") {
                                        return `static/js/portal.[name].[hash].js`;
                                    } else if (match[2] === "ResetPassword") {
                                        return `static/js/reset-password.[name].[hash].js`;
                                    } else if (match[2] === "Settings") {
                                        return `static/js/settings.[name].[hash].js`;
                                    } else {
                                        if (chunkInfo.name === "LoginLayout") {
                                            return `static/js/${match[1]}.Login.[hash].js`;
                                        }

                                        if (chunkInfo.name === "MinimalLayout") {
                                            return `static/js/${match[1]}.Minimal.[hash].js`;
                                        }

                                        return `static/js/${match[1]}.[name].[hash].js`;
                                    }
                                }
                            }

                            return `static/js/[name].[hash].js`;
                        }
                    },
                    entryFileNames: `static/js/[name].[hash].js`,
                },
            },
            sourcemap,
        },
        plugins: [
            checkerPlugin({
                eslint: { lintCommand: "eslint . --ext .js,.jsx,.ts,.tsx", useFlatConfig: true },
                typescript: { typescriptPath: "@typescript/native" },
            }),
            istanbulPlugin,
            tanstackRouter({
                autoCodeSplitting: true,
                // HMR has no use under Vitest, and its injected code would count against coverage in every route.
                codeSplittingOptions: { addHmr: mode !== "test" },
                routeFileIgnorePattern: "\\.test\\.tsx?$",
                target: "react",
            }),
            react(),
            svgr(),
            tailwindcss(),
        ],
        resolve: {
            tsconfigPaths: true,
        },
        server: {
            allowedHosts: ["login.example.com", ...allowedHosts],
            open: false,
            port: 3000,
            watch: {
                ignored: ["**/node_modules/**", "**/dist/**", "**/.*/**"],
            },
        },
        test: {
            coverage: {
                include: ["src/**/*.{js,jsx,ts,tsx}"],
                provider: "istanbul",
                reporter: ["text", "html", "clover", "json", "lcovonly"],
            },
            environment: "happy-dom",
            globals: true,
            reporters: ["default", "html"],
            setupFiles: ["src/setupTests.ts"],
        },
    };
});

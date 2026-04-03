module.exports = {
  apps: [
    {
      name: "video-server",
      script: "./video-server",
      cwd: __dirname,
      exec_mode: "fork",
      instances: 1,
      autorestart: true,
      watch: false,
      max_memory_restart: "512M",
      env: {
        APP_ENV: "production",
        SERVER_ADDR: ":8080",
      },
    },
  ],
};

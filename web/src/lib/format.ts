const bytesFormatter = new Intl.NumberFormat("zh-CN", {
  maximumFractionDigits: 1,
})

const dateFormatter = new Intl.DateTimeFormat("zh-CN", {
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
})

export function formatBytes(value: number) {
  if (value === 0) {
    return "0 B"
  }

  const units = ["B", "KB", "MB", "GB", "TB"]
  const index = Math.min(
    Math.floor(Math.log(value) / Math.log(1024)),
    units.length - 1
  )
  const size = value / 1024 ** index

  return `${bytesFormatter.format(size)} ${units[index]}`
}

export function formatDate(value: Date | string) {
  const date = typeof value === "string" ? new Date(value) : value
  return dateFormatter.format(date)
}

// 设备指纹:在 localStorage 中持久化一个 UUID,作为当前浏览器/设备的唯一标识。
// 登录时发送给后端,用于设备去重(同一设备换网络/IP 仍识别为同一台)。

const KEY = "mawt_device_id";

/** 获取当前设备 ID(首次访问时生成并持久化)。 */
export function getDeviceID(): string {
  let id = localStorage.getItem(KEY);
  if (!id) {
    id = crypto.randomUUID();
    localStorage.setItem(KEY, id);
  }
  return id;
}

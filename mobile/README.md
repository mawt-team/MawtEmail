# MawtEmail 安卓端(Webmail 封装)

用 [Capacitor](https://capacitorjs.com/) 把 `web/` 的 Webmail 客户端封装成安卓 APK。

- 默认:Webmail 构建产物直接打进 APK,离线可用,服务器地址在 App 内登录时填写
- 可选:构建时设 `MAWT_APP_SERVER_URL=https://mail.example.com`,APK 打开即加载线上地址

## 本地构建(Windows,需 Android Studio + JDK 17)

```powershell
cd web; npm run build          # 1. 构建 Webmail
cd ..\mobile
npm install                    # 2. 安装 Capacitor 依赖(首次)
npx cap add android            # 3. 生成 android/ 工程(首次, 之后不重复)
npx cap sync android           # 4. 同步 web 资源
cd android; .\gradlew assembleDebug   # 5. 打调试包: app\build\outputs\apk\debug\app-debug.apk
```

指向线上服务的发布包:

```powershell
$env:MAWT_APP_SERVER_URL="https://mail.example.com"
npx cap sync android
cd android; .\gradlew assembleRelease
```

## CI 自动构建

`release.yml` 在推送 `v*` tag 时自动构建:
`MawtEmail-android.apk`(release,debug 签名)并上传到 GitHub Releases。

正式上架应用商店前,把 `mobile/android/app` 里的 `signingConfig` 换成自己的 keystore 即可。

## 常用 Capacitor 命令

| 命令 | 说明 |
| --- | --- |
| `npx cap sync android` | 把 `web/dist` 同步进安卓工程 |
| `npx cap open android` | 用 Android Studio 打开工程 |
| `npx cap update` | 更新原生工程到最新 Capacitor 版本 |

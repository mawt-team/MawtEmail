# MawtEmail 安卓端(Webmail 封装)

用 [Capacitor](https://capacitorjs.com/) 把 `web/` 的 Webmail 客户端封装成安卓 APK。

- 默认:Webmail 构建产物直接打进 APK,离线可用,服务器地址在 App 内登录时填写
- 可选:构建时设 `MAWT_APP_SERVER_URL=https://mail.example.com`,APK 打开即加载线上地址;
  该地址也会作为默认值注入打包资源,App 首次启动自动持久化到本地缓存,登录页自动回显,
  无需手动填写(填写的地址同样会记住,下次打开不用重填)

## 本地构建(Windows,需 Android Studio + JDK 21)

> 注意:Capacitor 7 要求 **JDK 21**(JDK 17 会报 `无效的源发行版:21`)。
> 安卓 App 页面 origin 是 `https://localhost`,请求线上服务器属于跨域,
> 服务器需开启 CORS(后端已内置支持,默认放行 App 的 localhost 来源)。

```powershell
cd web; npm run build          # 1. 构建 Webmail
cd ..\mobile
npm install                    # 2. 安装 Capacitor 依赖(首次)
npx cap add android            # 3. 生成 android/ 工程(首次, 之后不重复)
.\scripts\generate-icons.ps1   # 4. 生成与登录页一致的 App 图标(首次与每次换图标后)
npx cap sync android           # 5. 同步 web 资源
cd android; .\gradlew assembleDebug   # 6. 打调试包: app\build\outputs\apk\debug\app-debug.apk
```

### App 图标与登录页一致

`scripts/generate-icons.ps1` 会把 `web/public/logo.png` 重采样为 1024x1024 并调用
`@capacitor/assets` 生成全套 mipmap 资源,保证 App 图标与 Webmail 登录页 Logo 同源一致。

### App 内服务器地址

APK 打包资源没有 `/api` 代理,首次登录前请在登录页顶部的「服务器地址」输入框填写
服务器地址(如 `https://mail.example.com`),否则会报
`Unexpected token '<', "<!doctype "... is not valid JSON`(请求打到了本地资源返回 HTML)。
设置 `MAWT_APP_SERVER_URL` 构建的 APK 会自动带上该地址,无需用户填写。

指向线上服务的发布包(同时注入默认服务器地址,App 首次启动自动填入并持久化):

```powershell
$env:MAWT_APP_SERVER_URL="https://mail.example.com"
cd ..\web
$env:VITE_APP_SERVER_URL=$env:MAWT_APP_SERVER_URL; npm run build   # 重新构建 Webmail(注入默认地址)
cd ..\mobile
npx cap sync android
cd android; .\gradlew assembleRelease
```

## 发布构建

手动打发布包并上传 GitHub Releases(仓库已不启用 Actions 自动构建):
`MawtEmail-android.apk`(release,debug 签名)。

正式上架应用商店前,把 `mobile/android/app` 里的 `signingConfig` 换成自己的 keystore 即可。

## 常用 Capacitor 命令

| 命令 | 说明 |
| --- | --- |
| `npx cap sync android` | 把 `web/dist` 同步进安卓工程 |
| `npx cap open android` | 用 Android Studio 打开工程 |
| `npx cap update` | 更新原生工程到最新 Capacitor 版本 |

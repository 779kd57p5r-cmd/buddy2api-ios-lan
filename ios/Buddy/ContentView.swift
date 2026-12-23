import SwiftUI
import Darwin

struct ContentView: View {
    @ObservedObject private var gw = Gateway.shared
    @State private var showPanel = false
    @AppStorage("autoStart") private var autoStart = true
    @AppStorage("keepAlive") private var keepAlive = true
    @AppStorage("keepAliveStrong") private var keepAliveStrong = false

    private var alertBinding: Binding<Bool> {
        Binding(get: { gw.alert != nil }, set: { if !$0 { gw.alert = nil } })
    }

    var body: some View {
        NavigationView {
            List {
                statusSection
                controlSection
                panelSection
                infoSection
                tipSection
            }
            .listStyle(InsetGroupedListStyle())
            .navigationBarTitle("Buddy 2API", displayMode: .large)
            .sheet(isPresented: $showPanel) {
                if let url = gw.panelURL {
                    PanelSheet(url: url)
                }
            }
            .alert("提示", isPresented: alertBinding) {
                Button("好", role: .cancel) { gw.alert = nil }
            } message: {
                Text(gw.alert ?? "")
            }
            .onAppear {
                if autoStart && !gw.running { gw.start() }
            }
        }
        .navigationViewStyle(StackNavigationViewStyle())
    }

    // MARK: - 分区

    private var statusSection: some View {
        Section {
            HStack(spacing: 14) {
                ZStack {
                    Circle()
                        .fill(gw.running ? Color.green.opacity(0.16) : Color.gray.opacity(0.16))
                        .frame(width: 44, height: 44)
                    Circle()
                        .fill(gw.running ? Color.green : Color.gray)
                        .frame(width: 13, height: 13)
                }
                VStack(alignment: .leading, spacing: 3) {
                    Text(gw.running ? "网关运行中" : "网关已停止")
                        .font(.headline)
                    Text(gw.running ? "http://\(gw.addr)" : "点下方按钮启动")
                        .font(.caption)
                        .foregroundColor(.secondary)
                    if gw.running {
                        Text(gw.keepAliveOn ? "后台保活已开启" : "后台保活未开启")
                            .font(.caption2)
                            .foregroundColor(gw.keepAliveOn ? .green : .orange)
                    }
                }
                Spacer()
                if gw.busy { ProgressView() }
            }
            .padding(.vertical, 4)
        }
    }

    private var controlSection: some View {
        Section {
            Button(action: {
                if gw.running { gw.stop() } else { gw.start() }
            }) {
                HStack {
                    Image(systemName: gw.running ? "stop.circle.fill" : "play.circle.fill")
                    Text(gw.running ? "停止网关" : "启动网关")
                }
            }
            .disabled(gw.busy)

            Toggle("打开 App 时自动启动", isOn: $autoStart)

            Toggle("后台保活（静音音频）", isOn: $keepAlive)
                .onChange(of: keepAlive) { on in
                    gw.applyKeepAlive(on)
                }

            if keepAlive {
                Toggle("保活强力模式（锁屏显示为播放中）", isOn: $keepAliveStrong)
                    .onChange(of: keepAliveStrong) { _ in
                        gw.applyKeepAlive(keepAlive)
                    }
            }
        }
    }

    private var panelSection: some View {
        Section(header: Text("管理面板")) {
            Button(action: { showPanel = true }) {
                HStack {
                    Image(systemName: "safari")
                    Text("打开管理面板")
                }
            }
            .disabled(!gw.running)

            Text("面板与原版 Web 后台一致：OAuth 登录、API Key 管理、官方余额、每日签到、成长任务、请求日志。")
                .font(.caption)
                .foregroundColor(.secondary)
        }
    }

    private var infoSection: some View {
        Section(header: Text("信息")) {
            infoRow("内核版本", gw.version)
            infoRow("监听", gw.running ? "0.0.0.0:10082（局域网已开放）" : "—")
            infoRow("本机访问", gw.running ? "127.0.0.1:10082" : "—")
            infoRow("局域网访问", gw.running ? "\(lanIP):10082" : "—")
            infoRow("运行时长", gw.running ? gw.uptimeText : "—")
            infoRow("后台保活", gw.keepAliveOn ? "已开启（静音音频）" : "未开启")
        }
    }

    private var tipSection: some View {
        Section(header: Text("使用提示")) {
            Text("· 本机访问：http://127.0.0.1:10082/v1")
            Text("· 局域网访问：http://\(lanIP):10082/v1（安卓手机等其它设备可连）")
            Text("· API Key 在管理面板中创建")
            Text("· 数据目录：文件 App → 我的 iPhone → Buddy 2API → Buddy2API")
            Text("· iOS 会在 App 进入后台后挂起服务，需要持续使用时请让 App 保持前台")
        }
        .font(.footnote)
    }

    /// 局域网 IP（用于展示给用户；获取失败回退为 127.0.0.1）
    private var lanIP: String {
        var result = "127.0.0.1"
        var ifaddrPtr: UnsafeMutablePointer<ifaddrs>? = nil
        guard getifaddrs(&ifaddrPtr) == 0, let ifaddr = ifaddrPtr else { return result }
        defer { freeifaddrs(ifaddrPtr) }
        var ptr: UnsafeMutablePointer<ifaddrs>? = ifaddr
        while ptr != nil {
            let interface = ptr!.pointee
            let addr = interface.ifa_addr
            if addr != nil && addr!.pointee.sa_family == UInt8(AF_INET) {
                let name = String(cString: interface.ifa_name)
                // WiFi(en0/en1) 或蜂窝(pdp_ip) 网卡，跳过回环与 APIPA 169.254
                if name != "lo0" && (name.hasPrefix("en") || name.hasPrefix("pdp")) {
                    var sin = sockaddr_in()
                    memcpy(&sin, addr, MemoryLayout<sockaddr_in>.size)
                    var buf = [CChar](repeating: 0, count: Int(INET_ADDRSTRLEN))
                    var rawAddr = sin.sin_addr
                    if inet_ntop(AF_INET, &rawAddr, &buf, socklen_t(buf.count)) != nil {
                        let ip = String(cString: buf)
                        if !ip.isEmpty && !ip.hasPrefix("169.254") { result = ip }
                    }
                }
            }
            ptr = interface.ifa_next
        }
        return result
    }

    private func infoRow(_ title: String, _ value: String) -> some View {
        HStack {
            Text(title)
            Spacer()
            Text(value)
                .foregroundColor(.secondary)
        }
    }
}

// round_mac_icon.swift — 给 macOS 应用图标烤圆角遮罩（纯系统框架，无第三方依赖）
//
// 背景：macOS 与 iOS 不同，**不会**给 Dock/启动台图标自动加圆角，圆角必须按
// Apple 官方网格（Big Sur 起的 macOS App Icon 模板）预先烤进图标位图：
//     1024×1024 画布，内容区 824×824 居中（四周留白 100px），圆角半径 185.4px
//     （= 824 的 22.5%，与 Apple 提供的 macOS App Icon 模板一致）。
// 不做这一步，Dock 里就是一块直角方块（iOS 会自动遮罩，macOS 不会）。
//
// 用法：swift round_mac_icon.swift <in.png> <out.png> [canvas] [box] [radius]
//   默认 canvas=1024 box=824 radius=185.4。输入不足 canvas 尺寸会先放大再裁圆角。
//
// 由 scripts/make_icns.py 在生成 iconset 前调用；也可独立使用。

import Foundation
import CoreGraphics
import ImageIO

func die(_ msg: String) -> Never {
    FileHandle.standardError.write(("round_mac_icon: " + msg + "\n").data(using: .utf8)!)
    exit(2)
}

let args = CommandLine.arguments
guard args.count >= 3 else { die("用法: swift round_mac_icon.swift <in.png> <out.png> [canvas] [box] [radius]") }
let inURL = URL(fileURLWithPath: args[1])
let outURL = URL(fileURLWithPath: args[2])
let canvas = args.count > 3 ? Int(args[3]) ?? 1024 : 1024
let box    = args.count > 4 ? Int(args[4]) ?? 824 : 824
let radius = args.count > 5 ? Double(args[5]) ?? 185.4 : 185.4

guard let src = CGImageSourceCreateWithURL(inURL as CFURL, nil),
      let img  = CGImageSourceCreateImageAtIndex(src, 0, nil) else {
    die("读不了输入图 \(inURL.path)")
}

let cs = CGColorSpace(name: CGColorSpace.sRGB)!
let ctx = CGContext(data: nil, width: canvas, height: canvas, bitsPerComponent: 8,
                    bytesPerRow: 0, space: cs,
                    bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
// 全画布透明打底，只留圆角矩形内容区。
ctx.clear(CGRect(x: 0, y: 0, width: canvas, height: canvas))
let margin = CGFloat(canvas - box) / 2
let shape = CGRect(x: margin, y: margin, width: CGFloat(box), height: CGFloat(box))
ctx.addPath(CGPath(roundedRect: shape, cornerWidth: radius, cornerHeight: radius, transform: nil))
ctx.clip()
// 输入图铺满内容区（多数输入就是 canvas 方形，此处等价于原样缩放）。
ctx.interpolationQuality = .high
ctx.draw(img, in: shape)

guard let out = ctx.makeImage(),
      let dest = CGImageDestinationCreateWithURL(outURL as CFURL, "public.png" as CFString, 1, nil) else {
    die("写不了输出图 \(outURL.path)")
}
CGImageDestinationAddImage(dest, out, nil)
guard CGImageDestinationFinalize(dest) else { die("PNG 编码失败") }

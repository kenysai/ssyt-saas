# Writes a one-page PDF whose Chinese text uses the non-embedded predefined CJK font STSong-Light with the
# UniGB-UCS2-H CMap (how many older Chinese PDF writers produce text). Synthetic content only.
import sys
pages = int(sys.argv[2]) if len(sys.argv) > 2 else 1
lines = [
    "测试候选人乙", "手机：137-0000-0002  邮箱：cjk.sample@example.com", "求职意向：测试工程师",
    "教育经历：2012.09 - 2016.06 示例理工大学 软件工程 本科", "工作经历：2016.07 - 至今 示例软件有限公司 高级测试工程师",
    "负责自动化测试平台的设计与开发，覆盖接口测试、性能测试与持续集成流水线。",
    "熟悉 Python、Java、Selenium、JMeter，了解 Docker 与 Linux 基础运维。",
]
def hexu16(s): return "<" + s.encode("utf-16-be").hex().upper() + ">"
content = "BT /F1 12 Tf 14 TL 56 780 Td\n" + "\n".join(f"{hexu16(l)} Tj T*" for l in lines) + "\nET\n"
# objects: 1 catalog, 2 pages, 3 content stream, 4 font, 5 cid font, then one page object per page (6...)
kids = " ".join(f"{6 + i} 0 R" for i in range(pages))
objs = [
 "<< /Type /Catalog /Pages 2 0 R >>",
 f"<< /Type /Pages /Kids [{kids}] /Count {pages} >>",
 f"<< /Length {len(content.encode())} >>\nstream\n{content}endstream",
 "<< /Type /Font /Subtype /Type0 /BaseFont /STSong-Light /Encoding /UniGB-UCS2-H /DescendantFonts [5 0 R] >>",
 "<< /Type /Font /Subtype /CIDFontType0 /BaseFont /STSong-Light /CIDSystemInfo << /Registry (Adobe) /Ordering (GB1) /Supplement 2 >> /DW 1000 >>",
] + ["<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 3 0 R /Resources << /Font << /F1 4 0 R >> >> >>"] * pages
out = bytearray(b"%PDF-1.4\n"); offs = []
for i, o in enumerate(objs, 1):
    offs.append(len(out)); out += f"{i} 0 obj\n{o}\nendobj\n".encode()
x = len(out)
out += f"xref\n0 {len(objs)+1}\n0000000000 65535 f \n".encode()
for o in offs: out += f"{o:010d} 00000 n \n".encode()
out += f"trailer\n<< /Size {len(objs)+1} /Root 1 0 R >>\nstartxref\n{x}\n%%EOF\n".encode()
open(sys.argv[1], "wb").write(out)

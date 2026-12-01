/** 作品有封面图时可直接展示原图；线装书样式在右侧绘制装订线，无图时按作品 ID 配色并添加竖排题签。 */
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { coverColor } from './coverColor'

interface Props {
  id: string
  title: string
  className?: string
  /** 开发目录中的作品：线装封面右下角显示开发标记 */
  dev?: boolean
  /** 缩略图（继续阅读的书签条）：题签留白，不写字 */
  compact?: boolean
  /** 封面图地址（作品的 cover 素材） */
  image?: string
  preferOriginal?: boolean
}

export function WorkCover({ id, title, className, dev, compact, image, preferOriginal = true }: Props) {
  const { t } = useTranslation()
  const src = image && `${image}?w=${compact ? 120 : 480}`
  if (src && preferOriginal) {
    return (
      <img
        src={src}
        alt={title}
        loading="lazy"
        className={cn('block aspect-[5/7] w-full rounded-[4px] object-cover', className)}
      />
    )
  }

  // 题签高度固定，标题越长字越小（容器查询单位 cqw 随封面宽度缩放）
  const len = Math.max(2, Array.from(title).length)
  return (
    <div
      className={cn(
        'relative aspect-[5/7] w-full overflow-hidden rounded-[2px_4px_4px_2px] select-none [container-type:inline-size]',
        // 内描边让深色封面在纯黑底上也有轮廓
        'shadow-[inset_0_0_0_1px_rgb(255_255_255/0.07),0_1px_0_rgb(0_0_0/0.18),0_10px_22px_-14px_rgb(0_0_0/0.55)]',
        className,
      )}
      style={{ backgroundColor: coverColor(id) }}
      aria-label={title}
      role="img"
    >
      {src ? (
        <img src={src} alt="" loading="lazy" className="absolute inset-0 size-full object-cover" />
      ) : (
        /* 布面纹理：极淡的经纬线 */
        <div
          className="absolute inset-0 opacity-[0.07] mix-blend-overlay"
          style={{
            backgroundImage:
              'repeating-linear-gradient(0deg, #fff 0 1px, transparent 1px 3px), repeating-linear-gradient(90deg, #000 0 1px, transparent 1px 4px)',
          }}
        />
      )}
      {/* 光泽：左上微亮 */}
      <div className="absolute inset-0 bg-[radial-gradient(120%_80%_at_15%_0%,rgb(255_255_255/0.10),transparent_60%)]" />

      {/* 右侧装订线 */}
      <svg
        className="absolute inset-y-0 right-0 h-full w-[13%]"
        viewBox="0 0 13 140"
        preserveAspectRatio="none"
        aria-hidden
      >
        <line x1="3" y1="0" x2="3" y2="140" stroke="rgb(0 0 0 / 0.28)" strokeWidth="0.8" />
        <line x1="3.8" y1="0" x2="3.8" y2="140" stroke="rgb(255 255 255 / 0.10)" strokeWidth="0.4" />
        {[16, 52, 88, 124].map((y) => (
          <g key={y}>
            <line x1="3" y1={y} x2="13" y2={y} stroke="rgb(240 236 226 / 0.55)" strokeWidth="1.1" />
            <circle cx="3" cy={y} r="0.9" fill="rgb(0 0 0 / 0.45)" />
          </g>
        ))}
      </svg>

      {/* 题签（封面图自带标题，不再加题签） */}
      <div
        hidden={!!image}
        className="absolute top-[7%] left-[11%] flex h-[60%] w-[23%] justify-center bg-[#ece6d6] p-[2.2cqw] shadow-[0_1px_2px_rgb(0_0_0/0.25)]"
      >
        <div className="flex h-full w-full justify-center border border-[#23345a]/25 py-[3cqw]">
          {!compact && (
            <span
              className="font-serif font-semibold whitespace-nowrap text-[#23345a] [text-orientation:upright] [writing-mode:vertical-rl]"
              style={{ fontSize: `min(9.5cqw, ${(60 / len).toFixed(2)}cqw)`, letterSpacing: '0.12em', lineHeight: 1 }}
            >
              {title}
            </span>
          )}
        </div>
      </div>

      {dev && !compact && (
        <span className="absolute right-[16%] bottom-[5%] rounded-[2px] border border-[#ece6d6]/60 px-[1.6cqw] py-[0.6cqw] font-serif text-[max(9px,5.5cqw)] leading-none text-[#ece6d6]/80">
          {t('library.dev')}
        </span>
      )}
    </div>
  )
}

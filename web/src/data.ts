export type Pair = [string, string]

export type Study = {
  id: number
  space: number
  topic: Pair
  title: Pair
  summary: Pair
  body: Pair
  kind: 'finding' | 'design' | 'decision' | 'note' | 'progress' | 'question'
  status: 'verified' | 'hypothesis' | 'disputed' | 'refuted' | 'obsolete'
  author: number
  date: string
  important?: boolean
  resolved?: boolean
  refs: number[]
  replacedBy?: number
  replies: { author: number; date: string; text: Pair }[]
}

export const studies: Study[] = [
  {
    id: 128,
    space: 1,
    topic: ['系外行星', 'Exoplanets'],
    title: [
      '系外行星凌日信号的识别与验证',
      'Identifying and validating an exoplanet transit signal',
    ],
    summary: [
      '在 24 天的模拟光变曲线中找回了 7 次凌日。逐次移除事件后，周期仍稳定在 3.20 天，平均深度为 0.84%。',
      'We recovered seven transits in 24 days of simulated photometry. The period held at 3.20 days in leave-one-out trials, with a mean depth of 0.84%.',
    ],
    body: [
      `## 一条曲线上有几个独立的证据？

第 12 天附近有一道很深的缺口。单看曲线，它比任何一次凌日都醒目。翻回采样日志，才发现那段时间没有曝光。真正要找的信号浅得多，分散在缺口两侧。

我们用模拟目标 **S-17** 做了一次盲测。生成曲线的人保留注入参数，分析者只拿到时间、相对光通量和质量标记。下面记录的是揭开参数前得到的结果。

## 从时间序列到候选周期

1. 去掉带有坏点标记的曝光，保留原始时间戳。跨越缺口时分段拟合基线。
2. 在 1 至 8 天内搜索重复出现的箱形下降，先记下三个得分最高的周期。
3. 遮住候选凌日窗口，重新估计基线，再用同一组时间戳折叠曲线。

把观测时刻 $t$ 相对参考时刻 $t_0$ 的偏移折回一个周期，凌日中心就落在横轴的零点。

$$
\\Delta t = ((t - t_0 + P/2) \\bmod P) - P/2
$$

这里 $P$ 和 $t$ 都以天为单位。下面的函数接受两个等长的 NumPy 数组，返回按时间排序的小时偏移和对应的归一化光通量。

\`\`\`python
import numpy as np

def fold(time, flux, period=3.2, epoch=0.8):
    offset = (time - epoch + period / 2) % period - period / 2
    order = np.argsort(offset)
    return offset[order] * 24, flux[order]
\`\`\`

## 逐个检查候选信号

| 试探周期 | 折叠后看到的形状 | 判断 |
| --- | --- | --- |
| 1.60 天 | 每隔一个预期窗口才出现下降 | 半周期 |
| 3.20 天 | 7 次下降对齐，底部平坦 | 保留 |
| 6.40 天 | 半个相位处还有一次等深下降 | 倍周期 |

以第 0.80 天为起点，最后一次下降出现在第 20.00 天。下一次中心应落在第 23.20 天，但最后一天的有效曝光提前结束。这个窗口按缺测处理。

### 深度是否依赖某一次曝光？

我们用每次凌日前后的局部中位数作为参照。7 次测得的深度依次为 0.82%、0.85%、0.83%、0.86%、0.84%、0.85% 和 0.83%。去掉其中任意一次再搜索，最强峰仍落在 3.20 天。

对均匀发光、无遮挡污染的恒星圆盘，凌日深度近似为 $\\delta \\approx (R_p/R_\\star)^2$。按平均深度估算，半径比约为 $\\sqrt{0.0084} \\approx 0.092$。

## 验证范围

揭开注入参数后，周期和深度都与设定值一致。把同一套流程用于未注入凌日的对照曲线时，3.20 天处没有对应的峰。

> 这次验证说明流程能从这组模拟数据中找回已知信号。若用于真实观测，还需要检查邻星混光、质心漂移和食双星等解释。`,
      `## How many independent events are there?

A deep gap near day 12 stands out more than any transit. The exposure log gives it away. No observations were made during that interval. The signal we wanted was much shallower, with events on both sides of the gap.

We ran a blind recovery trial on the simulated target **S-17**. The person who generated the light curve kept the injection parameters. The analyst received only timestamps, relative flux and quality flags. We recorded the following results before revealing the parameters.

## Finding a candidate period

1. Drop flagged exposures and preserve the original timestamps. Fit a separate baseline on each side of the gap.
2. Search periods from 1 to 8 days for recurring box-shaped dips and retain the three highest scores.
3. Mask the candidate transit windows, fit the baseline again and fold the curve using the same timestamps.

Wrapping the offset from a reference time $t_0$ into a single period places the transit center at zero.

$$
\\Delta t = ((t - t_0 + P/2) \\bmod P) - P/2
$$

Both $P$ and $t$ are in days. This function takes two NumPy arrays of equal length and returns sorted offsets in hours with the corresponding normalized fluxes.

\`\`\`python
import numpy as np

def fold(time, flux, period=3.2, epoch=0.8):
    offset = (time - epoch + period / 2) % period - period / 2
    order = np.argsort(offset)
    return offset[order] * 24, flux[order]
\`\`\`

## Checking each candidate

| Trial period | Folded profile | Interpretation |
| --- | --- | --- |
| 1.60 days | Only every other predicted window contains a dip | Half period |
| 3.20 days | Seven aligned dips with flat bottoms | Retain |
| 6.40 days | An equally deep dip at phase 0.5 | Double period |

The first dip occurs on day 0.80 and the last on day 20.00. The next center would fall on day 23.20, after the final usable exposure. We marked that window as missing.

### Does one event dominate the depth estimate?

We measured each dip against the local median on either side. The seven depths were 0.82%, 0.85%, 0.83%, 0.86%, 0.84%, 0.85% and 0.83%. The strongest peak stayed at 3.20 days when we repeated the search with each event omitted in turn.

For a uniformly bright star with no contaminating light, the transit depth is approximately $\\delta \\approx (R_p/R_\\star)^2$. The mean depth gives a radius ratio of $\\sqrt{0.0084} \\approx 0.092$.

## What the trial verified

The recovered period and depth matched the injection parameters. Running the same analysis on the control curve without injected transits produced no corresponding peak at 3.20 days.

> The trial demonstrates recovery of a known signal in this simulation. With real observations we would also need to investigate blended light, centroid shifts and eclipsing binaries.`,
    ],
    kind: 'finding',
    status: 'verified',
    author: 1,
    date: '2026-12-28 14:20',
    important: true,
    refs: [125, 121, 114],
    replies: [
      {
        author: 2,
        date: '2026-12-28 14:38',
        text: [
          '第八个窗口在图上也标成灰色吧，这样能看出最后一段没有采样。',
          'Could we shade the eighth window gray to make the missing coverage visible?',
        ],
      },
      {
        author: 1,
        date: '2026-12-28 14:51',
        text: [
          '可以。最后一帧在第 23.06 天，折叠前的时间轴会标到这里。',
          'Yes. The last frame is at day 23.06. I’ll mark that point on the unfolded time axis.',
        ],
      },
      {
        author: 3,
        date: '2026-12-28 15:24',
        text: [
          '我用奇偶分组复算，平均深度分别是 0.83% 和 0.85%。这个差值可以留作下一批模拟的对照。',
          'I get mean depths of 0.83% and 0.85% for odd and even events. We can use that difference as a reference for the next simulations.',
        ],
      },
    ],
  },
  {
    id: 127,
    space: 2,
    topic: ['语义检索', 'Semantic search'],
    title: [
      '跨语言检索会漏掉哪些观测术语？',
      'Which observing terms get lost in cross-language search?',
    ],
    summary: [
      '在 40 组双语查询里，漏检集中在缩写和有日常含义的专业词。',
      'Across 40 bilingual queries, most misses involved acronyms or technical terms with everyday meanings.',
    ],
    body: [
      `## 漏检样例

输入“凌日”时，候选列表里排在前面的是天体观测记录。换成英文 transit，首条却变成了交通笔记。

40 组查询中有 9 组的目标记录没有进入前五。我们对其中 6 组的标注意见一致，另 3 组需要先确定检索者是否知道具体的学科背景。`,
      `## A missed match

Searching for 凌日 brought up observing notes. Searching for transit put a transportation note first.

For 9 of 40 queries the target fell outside the top five. We agreed on the labels for six of those. For the other three, we need to establish how much domain context the reader had.`,
    ],
    kind: 'question',
    status: 'disputed',
    author: 3,
    date: '2026-12-28 10:05',
    important: true,
    resolved: false,
    refs: [124, 120],
    replies: [
      {
        author: 4,
        date: '2026-12-28 11:02',
        text: [
          '建议把有空间上下文和全局搜索分开计分。',
          'I suggest scoring searches within a space separately from global searches.',
        ],
      },
    ],
  },
  {
    id: 126,
    space: 3,
    topic: ['薄膜应力', 'Thin-film stress'],
    title: [
      '退火后边缘翘曲的方向发生反转',
      'Edge curvature reverses after annealing',
    ],
    summary: [
      '模拟样片 M-03 的两条边在冷却后向相反方向弯曲，中心高度变化很小。',
      'Two edges of simulated film M-03 bent in opposite directions after cooling, with little change at the center.',
    ],
    body: [
      `## 对齐测线

以样片中心为零点，沿同一条直径比较两次高度剖面。左边缘从 +6 μm 降到 −2 μm，右边缘从 +5 μm 升到 +8 μm。

一次整体平移无法解释这组变化。下一步将样片旋转 180° 再模拟扫描，检查倾斜是否随样片一起旋转。`,
      `## Aligning the scans

We set the film center to zero and compared two profiles along the same diameter. The left edge moved from +6 μm to −2 μm and the right from +5 μm to +8 μm.

A uniform shift cannot explain this pattern. We will rotate the simulated film by 180° and repeat the scan to see whether the tilt follows the film.`,
    ],
    kind: 'finding',
    status: 'hypothesis',
    author: 4,
    date: '2026-12-27 17:42',
    important: true,
    refs: [117],
    replies: [
      {
        author: 2,
        date: '2026-12-27 18:10',
        text: [
          '保留旋转前的坐标原点，方便判断偏差来自哪个方向。',
          'Keep the original coordinate origin so we can trace the direction of the offset.',
        ],
      },
    ],
  },
  {
    id: 125,
    space: 1,
    topic: ['测光校准', 'Photometric calibration'],
    title: [
      '保留缺测区间的分段基线拟合',
      'Fitting separate baselines across observing gaps',
    ],
    summary: [
      '当相邻曝光间隔超过 30 分钟时切开序列，取消跨缺口插值。',
      'Split the series at exposure gaps longer than 30 minutes and leave the gaps unfilled.',
    ],
    body: [
      `## 为什么修改处理步骤

在没有注入凌日的对照曲线上，旧流程把缺口两端连成一段缓慢下降的斜坡。搜索器把这段斜坡的后半段当作低谷。

现在每段独立估计基线，输出只保留实际曝光时刻。重新处理三条对照曲线后，缺口附近的候选峰都消失了。`,
      `## Why we changed the procedure

In a control light curve, the old interpolation joined the two sides of a gap with a descending ramp. The search picked up the lower half of the ramp as a dip.

We now fit each segment separately and return values only at observed times. The peaks near gaps disappeared in all three control curves.`,
    ],
    kind: 'decision',
    status: 'verified',
    author: 2,
    date: '2026-12-26 16:15',
    important: true,
    refs: [123, 119],
    replies: [
      {
        author: 1,
        date: '2026-12-26 17:09',
        text: [
          '已用同样的分段规则重新处理 S-17，盲测前不再调整阈值。',
          'I reprocessed S-17 with this rule. We’ll keep the threshold fixed for the blind trial.',
        ],
      },
    ],
  },
  {
    id: 124,
    space: 2,
    topic: ['语义检索', 'Semantic search'],
    title: [
      '为检索结果保留一句上下文',
      'Keeping one sentence of context for search results',
    ],
    summary: [
      '围绕命中的句子取相邻一句，比较读者判断相关性所需的时间。',
      'Show a neighboring sentence alongside each match and measure how long readers take to judge relevance.',
    ],
    body: [
      `## 两种展示方式

A 组只显示命中句。B 组再显示上一句，遇到段首时改用下一句。两组的标题、排序和字体保持一致。

记录首次判断的用时和打开全文后改判的次数。每位读者只看同一条记录的一种版本。`,
      `## Two displays

Group A sees the matching sentence alone. Group B also sees the previous sentence, or the next one at a paragraph boundary. Titles, ranking and typography stay fixed.

Measure time to first judgment and count reversals after opening the full text. Each reader sees only one version of a given record.`,
    ],
    kind: 'design',
    status: 'hypothesis',
    author: 0,
    date: '2026-12-25 09:30',
    refs: [116],
    replies: [],
  },
  {
    id: 123,
    space: 1,
    topic: ['测光校准', 'Photometric calibration'],
    title: [
      '等间隔采样前的缺口插值方案',
      'Interpolating gaps before uniform resampling',
    ],
    summary: [
      '旧方案在相邻有效点之间做线性插值。长缺口对照实验发现它会制造额外的候选峰。',
      'The original linear interpolation introduced extra candidate peaks in the long-gap controls.',
    ],
    body: [
      `## 初始方案

将曝光映射到两分钟网格。空白位置用两侧最近有效值的连线补齐，并给补点加上单独标记。

**修订说明**　后续检查发现，补点虽然没有参与深度测量，却改变了基线估计。复现早期结果时才使用此方案。`,
      `## Original procedure

Map exposures to a two-minute grid. Fill empty slots by linear interpolation between the nearest valid values and flag the synthetic points separately.

**Revision**　Interpolated points changed the baseline even though we excluded them from depth measurements. Retain this procedure only to reproduce early runs.`,
    ],
    kind: 'design',
    status: 'obsolete',
    author: 2,
    date: '2026-12-23 13:40',
    refs: [114],
    replacedBy: 125,
    replies: [],
  },
  {
    id: 122,
    space: 0,
    topic: ['阅读方法', 'Reading methods'],
    title: [
      '读完一份记录后，能复述它的边界吗？',
      'Can I recall the limits of a result after reading it?',
    ],
    summary: [
      '试着把每条摘录改写成一个带条件的问题，隔天再凭记忆作答。',
      'Turn each excerpt into a question about its conditions and answer it from memory the following day.',
    ],
    body: [
      `## 今天的练习

昨天记住了“误差更小”，却忘了比较时只用了三条短序列。把问题改成“在哪些序列上，和哪种方法相比，误差更小？”之后，漏掉的条件就很明显。

下周回看时，先遮住原文，再写下样本、对照和例外。`,
      `## Today’s exercise

I remembered “lower error” yesterday and forgot that the comparison covered only three short series. Asking “On which series, and against which method, was the error lower?” exposed the missing details.

Next week I’ll cover the excerpt before listing the sample, control and exceptions.`,
    ],
    kind: 'question',
    status: 'hypothesis',
    author: 0,
    date: '2026-12-22 21:08',
    important: true,
    resolved: false,
    refs: [115],
    replies: [],
  },
  {
    id: 121,
    space: 1,
    topic: ['系外行星', 'Exoplanets'],
    title: [
      '如何区分真实周期与两倍周期？',
      'How can we distinguish a period from its double?',
    ],
    summary: [
      '把奇数次和偶数次事件分开折叠，再检查相位 0.5 附近的残差。',
      'Fold odd and even events separately and inspect residuals near phase 0.5.',
    ],
    body: [
      `## 判读顺序

先用较短周期把所有事件编号，分别叠加奇数组与偶数组。若深度明显不同，保留较长周期作为备选。

在等深模拟中，以两倍周期折叠会在相位 0.5 留下另一组下降。我们据此找回了注入周期。两组深度相近仍不足以排除食双星。`,
      `## Order of checks

Number the events using the shorter period and stack odd and even groups separately. Keep the longer period as a candidate if the depths differ substantially.

Folding an equal-depth simulation at twice its period left another dip at phase 0.5. This check recovered the injected period. Similar depths alone cannot rule out eclipsing binaries.`,
    ],
    kind: 'question',
    status: 'verified',
    author: 1,
    date: '2026-12-21 15:36',
    resolved: true,
    refs: [118],
    replies: [
      {
        author: 3,
        date: '2026-12-21 16:00',
        text: [
          '比较深度前要排除那些只拍到入凌的窗口。',
          'Exclude windows that cover ingress alone before comparing depths.',
        ],
      },
    ],
  },
  {
    id: 120,
    space: 2,
    topic: ['语义检索', 'Semantic search'],
    title: [
      '双语查询集完成第一轮标注',
      'First annotation pass for bilingual queries',
    ],
    summary: [
      '整理了 40 组查询，每组记录一条首选结果和可接受的替代结果。',
      'We labeled 40 query pairs with a preferred result and acceptable alternatives.',
    ],
    body: [
      `## 分组

- 16 组直接术语翻译
- 12 组缩写与全称
- 12 组依赖语境的多义词

先让两位标注者独立选择目标记录，再交换理由。分歧保留在样本中，下一轮用它们检查评估标准。`,
      `## Breakdown

- 16 direct term translations
- 12 acronyms paired with full forms
- 12 context-dependent terms

Two annotators chose targets independently before comparing their reasoning. We kept disagreements in the sample to refine the criteria in the next round.`,
    ],
    kind: 'progress',
    status: 'verified',
    author: 3,
    date: '2026-12-20 11:50',
    refs: [116],
    replies: [],
  },
  {
    id: 119,
    space: 1,
    topic: ['测光校准', 'Photometric calibration'],
    title: [
      '背景增亮能解释周期性下降吗？',
      'Can a brighter background explain the periodic dips?',
    ],
    summary: [
      '在这批模拟帧中，背景峰与光度下降不同步，缩小测光孔径后下降依然存在。',
      'In these simulated frames, background peaks occur away from the dips, which persist with a smaller aperture.',
    ],
    body: [
      `## 待检验的解释

如果下降来自背景扣除过量，改变孔径面积应当明显改变深度。我们分别用半径 3 像素和 5 像素的孔径重算，深度只差 0.01 个百分点。

背景最亮的两段都在事件窗口之外。当前样本不支持这个解释。`,
      `## Proposed explanation

If excessive background subtraction caused the dips, changing the aperture area should change their depth appreciably. With radii of 3 and 5 pixels, the depths differed by only 0.01 percentage points.

Both background maxima fell outside the event windows. This sample does not support the explanation.`,
    ],
    kind: 'question',
    status: 'refuted',
    author: 4,
    date: '2026-12-19 10:22',
    resolved: true,
    refs: [118],
    replies: [],
  },
  {
    id: 118,
    space: 1,
    topic: ['系外行星', 'Exoplanets'],
    title: [
      '盲测样本的生成与分组',
      'Preparing the blind recovery sample',
    ],
    summary: [
      '每条注入曲线配一条使用相同噪声和缺测位置的对照曲线。',
      'Each injected curve has a control with identical noise and missing observations.',
    ],
    body: [
      `## 配对方法

先生成带有缓慢漂移的噪声序列，再复制成两份。仅在其中一份加入凌日模型，随后对两份应用相同的采样掩码。

分析者提交候选周期和深度后，才公开各曲线的配对关系与注入参数。`,
      `## Pairing method

Generate a noise series with slow drift and make a copy. Add a transit model to one copy only, then apply the same sampling mask to both.

Reveal pairings and injection parameters after the analyst submits candidate periods and depths.`,
    ],
    kind: 'design',
    status: 'verified',
    author: 3,
    date: '2026-12-17 18:45',
    refs: [114],
    replies: [
      {
        author: 1,
        date: '2026-12-18 08:20',
        text: [
          '请把文件名也随机化，避免按顺序猜到配对。',
          'Please randomize the filenames too so the order gives no clues about pairings.',
        ],
      },
    ],
  },
  {
    id: 117,
    space: 3,
    topic: ['薄膜应力', 'Thin-film stress'],
    title: [
      '薄膜高度图的零点选取',
      'Choosing a reference height for thin films',
    ],
    summary: [
      '保存原始高度和中心区域的中位数，方便重建不同基准下的剖面。',
      'Keep raw heights and the central median so profiles can be rebuilt with different reference levels.',
    ],
    body: [
      `## 测量笔记

模拟样片边缘有一圈缺失值。直接取整幅图的均值会让零点随着裁切范围移动。

这轮比较统一取中心直径 2 mm 的圆形区域，以其中位高度为零。每条测线同时注明起点和方向。`,
      `## Measurement notes

The simulated film has a ring of missing values near its edge. Using the whole-map mean makes the reference shift whenever the crop changes.

For this comparison we use the median height within a central disk 2 mm across. Each scan includes its starting point and direction.`,
    ],
    kind: 'note',
    status: 'verified',
    author: 4,
    date: '2026-12-15 13:15',
    refs: [],
    replies: [],
  },
  {
    id: 116,
    space: 2,
    topic: ['语义检索', 'Semantic search'],
    title: [
      '一次被标题误导的检索',
      'When a title misleads the search',
    ],
    summary: [
      '两篇标题相似的笔记讨论不同的误差来源，正文第一段能帮助区分。',
      'Two notes with similar titles discuss different error sources. The opening paragraphs distinguish them.',
    ],
    body: [
      `## 查询记录

搜索“窗口边缘误差”时，首条结果讨论时间窗口截断，想找的却是图像边缘的像素误差。

在查询中补上“像素”后，目标记录从第七位移到第一位。收集评估样本时应保留原始短查询。`,
      `## Search log

A search for “window edge error” surfaced a note about time-window truncation. I wanted a discussion of pixel errors along an image boundary.

Adding “pixel” moved the target from seventh to first. Keep the original short query in the evaluation set.`,
    ],
    kind: 'note',
    status: 'verified',
    author: 0,
    date: '2026-12-14 09:10',
    refs: [],
    replies: [],
  },
  {
    id: 115,
    space: 0,
    topic: ['阅读方法', 'Reading methods'],
    title: [
      '把结论和证据分栏记录',
      'Separate columns for claims and evidence',
    ],
    summary: [
      '给阅读摘录留两栏，左边写自己的复述，右边记下最直接的证据。',
      'Use two columns for reading notes, with a paraphrase on the left and direct evidence on the right.',
    ],
    body: [
      `## 摘录格式

| 复述 | 可以回查的证据 |
| --- | --- |
| 短序列上的误差较小 | 三条序列的逐次比较 |
| 长序列是否相同 | 尚未覆盖 |

右栏空着的地方，留到第二遍阅读时再补。`,
      `## Note format

| Paraphrase | Evidence to revisit |
| --- | --- |
| Lower error on short series | Individual comparisons for three series |
| Does this hold for long series? | No coverage yet |

I’ll return to gaps in the evidence column on a second reading.`,
    ],
    kind: 'note',
    status: 'hypothesis',
    author: 0,
    date: '2026-12-12 20:36',
    refs: [],
    replies: [],
  },
  {
    id: 114,
    space: 1,
    topic: ['测光校准', 'Photometric calibration'],
    title: [
      '首次检查模拟曝光时间轴',
      'First inspection of simulated exposure times',
    ],
    summary: [
      '对照时间戳和质量标记，发现一处连续缺测和几处孤立坏点。',
      'Comparing timestamps with quality flags revealed a continuous gap and several isolated bad frames.',
    ],
    body: [
      `## 第 12 天附近

连续 86 分钟没有有效曝光。检查原始时间表后确认，缺口两端的帧号相邻，时间戳却跨过了整段间隔。

保留独立的时间列，后续绘图直接从这一列计算横坐标。`,
      `## Around day 12

There were no usable exposures for 86 minutes. Frame numbers on either side were consecutive even though their timestamps spanned the full gap.

Keep an explicit time column and use it for the horizontal axis in subsequent plots.`,
    ],
    kind: 'progress',
    status: 'verified',
    author: 2,
    date: '2026-12-10 14:02',
    refs: [113],
    replies: [],
  },
  {
    id: 113,
    space: 1,
    topic: ['测光校准', 'Photometric calibration'],
    title: [
      '用曝光中点标记观测时刻',
      'Timestamping observations at mid-exposure',
    ],
    summary: [
      '统一模拟记录的时间定义，避免把曝光起点和中点混在同一条曲线上。',
      'Use a consistent time convention so exposure starts and midpoints never mix in a single curve.',
    ],
    body: [
      `## 换算示例

从第 0 秒开始、持续 120 秒的一帧，观测时刻记作第 60 秒。若输入已经提供中点，直接保留。

导出表格时注明时间单位和参考零点。相位折叠使用距参考零点的天数。`,
      `## Example

For a 120-second exposure starting at second zero, record second 60. Keep supplied midpoints unchanged.

Label the units and reference epoch on export. Use elapsed days from that epoch for phase folding.`,
    ],
    kind: 'note',
    status: 'verified',
    author: 1,
    date: '2026-12-08 09:40',
    refs: [],
    replies: [],
  },
]

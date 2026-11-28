import 'package:flutter/material.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/theme/tokens.dart';
import '../../../l10n/app_localizations.dart';
import '../../components/components.dart';
import '../home/home.dart';
import 'servers_grouping.dart';

/// Server entry card displaying country flag, remarks, `meta.serverDescription`,
/// `LatencyChip`, cached geo exit IP (respecting Streamer Mode), network tags,
/// and favorite toggle button (`TDD §6.5.2`).
class ServerListCard extends StatelessWidget {
  const ServerListCard({
    super.key,
    required this.server,
    required this.isSelected,
    required this.streamerMode,
    this.isPinnedPool = false,
    this.onTap,
    this.onToggleFavorite,
  });

  final pb.ServerSummary server;
  final bool isSelected;
  final bool streamerMode;
  final bool isPinnedPool;
  final VoidCallback? onTap;
  final VoidCallback? onToggleFavorite;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final bool isStub = server.serverClass == pb.ServerClass.SERVER_CLASS_STUB;
    final bool isPool = server.serverClass == pb.ServerClass.SERVER_CLASS_POOL;
    final String effectiveCountry = resolveServerCountryCode(server);
    final String flag = countryCodeToFlag(effectiveCountry);

    final String title = isPool && server.remarks.isNotEmpty
        ? '${l10n.nodeAutoLabel} · ${server.remarks}'
        : (server.remarks.isNotEmpty
            ? server.remarks
            : (isPool ? l10n.nodeAutoLabel : server.entryId));

    final String? formattedExitIp = server.exitIp.trim().isNotEmpty
        ? (streamerMode ? maskIpAddress(server.exitIp) : server.exitIp.trim())
        : null;

    final String geoCode = server.geoCountryCode.trim().isNotEmpty
        ? server.geoCountryCode.trim().toUpperCase()
        : '';
    final String geoFlag = countryCodeToFlag(geoCode);
    final String geoLine = <String>[
      if (geoFlag.isNotEmpty) geoFlag,
      if (geoCode.isNotEmpty) geoCode,
      if (formattedExitIp != null) formattedExitIp,
    ].join(' ');

    return Material(
      color: isSelected ? palette.surfaceHi : palette.surface,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        side: BorderSide(
          color: isSelected
              ? palette.accent
              : (isPinnedPool ? palette.info : palette.outline),
          width: AppTokens.outlineWidth,
        ),
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: isStub ? null : onTap,
        hoverColor: palette.surfaceHi,
        child: ConstrainedBox(
          constraints: const BoxConstraints(
            minHeight: AppTokens.minTouchTarget,
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppTokens.space12,
              vertical: AppTokens.space12,
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                Row(
                  children: <Widget>[
                    if (isPool)
                      Icon(
                        Icons.auto_awesome,
                        size: 20,
                        color: palette.accent,
                      )
                    else if (flag.isNotEmpty)
                      Text(flag, style: textTheme.titleMedium)
                    else
                      Icon(
                        isStub ? Icons.block_outlined : Icons.public,
                        size: 20,
                        color: palette.textDim,
                      ),
                    const SizedBox(width: AppTokens.space12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisSize: MainAxisSize.min,
                        children: <Widget>[
                          Text(
                            title,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: textTheme.bodyLarge?.copyWith(
                              color: isStub ? palette.textDim : palette.text,
                              fontWeight: isSelected || isPool
                                  ? FontWeight.w600
                                  : FontWeight.w400,
                            ),
                          ),
                          if (server.description.trim().isNotEmpty) ...<Widget>[
                            const SizedBox(height: AppTokens.space4),
                            Text(
                              server.description.trim(),
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: textTheme.bodySmall?.copyWith(
                                color: palette.textDim,
                              ),
                            ),
                          ],
                        ],
                      ),
                    ),
                    const SizedBox(width: AppTokens.space8),
                    if (!isStub)
                      LatencyChip(
                        latencyMs:
                            server.latencyMs > 0 ? server.latencyMs : null,
                      ),
                    if (!isStub && onToggleFavorite != null) ...<Widget>[
                      const SizedBox(width: AppTokens.space4),
                      IconButton(
                        onPressed: onToggleFavorite,
                        tooltip: server.isFavorite
                            ? l10n.serversRemoveFavoriteTooltip
                            : l10n.serversAddFavoriteTooltip,
                        constraints: const BoxConstraints(
                          minWidth: AppTokens.minTouchTarget,
                          minHeight: AppTokens.minTouchTarget,
                        ),
                        icon: Icon(
                          server.isFavorite ? Icons.star : Icons.star_border,
                          size: 20,
                          color:
                              server.isFavorite ? palette.warn : palette.textDim,
                        ),
                      ),
                    ],
                  ],
                ),
                if (geoLine.isNotEmpty ||
                    server.networkTags.isNotEmpty ||
                    (isPool && server.nodeCount > 0) ||
                    isStub) ...<Widget>[
                  const SizedBox(height: AppTokens.space8),
                  Wrap(
                    spacing: AppTokens.space8,
                    runSpacing: AppTokens.space4,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: <Widget>[
                      if (isStub)
                        _MetaTagChip(
                          label: l10n.serversStubBadge,
                          fgColor: palette.warnText,
                        ),
                      if (isPool && server.nodeCount > 0)
                        _MetaTagChip(
                          label: l10n.serversNodeCount(server.nodeCount),
                          fgColor: palette.accentText,
                        ),
                      for (final String tag in server.networkTags)
                        if (tag.trim().isNotEmpty)
                          _MetaTagChip(
                            label: formatNetworkTagLabel(tag),
                            fgColor: palette.info,
                          ),
                      if (geoLine.isNotEmpty)
                        Text(
                          '$geoLine · ${l10n.geoAttributionNote}',
                          style: AppTokens.tabularFigures(
                            (textTheme.bodySmall ?? const TextStyle())
                                .copyWith(color: palette.textDim),
                          ),
                        ),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _MetaTagChip extends StatelessWidget {
  const _MetaTagChip({
    required this.label,
    required this.fgColor,
  });

  final String label;
  final Color fgColor;

  @override
  Widget build(BuildContext context) {
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: palette.bg,
        borderRadius: BorderRadius.circular(AppTokens.radiusFull),
        border: Border.all(
          color: palette.outline,
          width: AppTokens.outlineWidth,
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: AppTokens.space8,
          vertical: AppTokens.space4,
        ),
        child: Text(
          label,
          style: textTheme.labelMedium?.copyWith(color: fgColor),
        ),
      ),
    );
  }
}

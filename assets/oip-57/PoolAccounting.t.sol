// SPDX-License-Identifier: LGPL-3.0-only
pragma solidity ^0.8.30;

import {DelegationPool} from "src/DelegationPool.sol";
import {ValidatorSet} from "src/ValidatorSet.sol";
import {IDelegationPool} from "src/interfaces/IDelegationPool.sol";

import {StakeHubTest} from "./StakeHub.t.sol";
import {signValidatorAuthorization} from "./helpers/ValidatorAuthorization.sol";

/// @title OIP-57 pool accounting checks
/// @notice Exercises the proposal examples using the StakeHub release fixture.
contract PoolAccountingTest is StakeHubTest {
    function test_distributeReward_withdrawCancelTransferAndRestake() public {
        _activatePosa();
        vm.prank(admin);
        stakeHub.setStakeTransferAccount(operator2);
        vm.prank(operator);
        stakeHub.stake{value: 80 ether}();
        vm.prank(operator2);
        stakeHub.stake{value: 20 ether}();
        vm.prank(REWARD_HUB_ADDR);
        (uint256 pooled, uint256 commission, uint256 unpaid, bool ok) = delegationPool.distributeReward{value: 1 ether}(10 ether, 1.5 ether, operator2);
        assertTrue(ok);
        assertEq(pooled, 9.5 ether);
        assertEq(commission, 1.5 ether);
        assertEq(unpaid, 0);
        assertEq(stakeHub.getEarnedReward(operator), 7.6 ether);
        assertEq(stakeHub.getEarnedReward(operator2), 1.9 ether);
        assertEq(stakeHub.getStakedAmount(operator2), 21.5 ether);

        vm.prank(operator);
        assertEq(stakeHub.unstake(20 ether), 21.9 ether);
        assertEq(stakeHub.getEarnedReward(operator), 5.7 ether);
        assertEq(stakeHub.getTotalStaked(), 81.5 ether);
        IDelegationPool.UnbondingInfo memory request = stakeHub.getUnbondingInfo(operator)[0];
        vm.prank(operator);
        stakeHub.cancelUnstake(0, request.amount, request.unbondTime);
        assertEq(stakeHub.getStakedAmount(operator), 81.9 ether);

        vm.prank(operator);
        assertEq(stakeHub.transferStake(operator2, type(uint256).max), 5.7 ether);
        assertEq(stakeHub.getStakedAmount(operator), 0);
        assertEq(stakeHub.getStakedAmount(operator2), 109.1 ether);
        assertEq(stakeHub.getTotalStaked(), 109.1 ether);
        assertEq(stakeHub.getEarnedReward(operator2), 1.9 ether);
        vm.prank(operator2);
        stakeHub.restakeReward();
        assertEq(stakeHub.getTotalStaked(), 111 ether);
        assertEq(address(delegationPool).balance, 111 ether);
    }

    function test_restakeReward_activationBackfill() public {
        uint256 height = vm.getBlockNumber();
        vm.startPrank(admin);
        delegationPool.setRewardPerBlock(1 ether);
        delegationPool.setPosaActivation(height + 5);
        vm.stopPrank();
        vm.roll(height + 2);
        vm.startPrank(operator);
        stakeHub.stake{value: 20 ether}();
        assertEq(stakeHub.getEarnedReward(operator), 2 ether);
        assertEq(stakeHub.unstake(10 ether), 10 ether);
        assertEq(protocolReserve.forfeitureBalance(), 1 ether);
        vm.roll(height + 5);
        assertEq(delegationPool.previewEarned(operator), 1 ether);
        assertEq(stakeHub.restakeReward(), 3 ether);
        assertEq(stakeHub.getStakedAmount(operator), 13 ether);
        assertEq(stakeHub.getUnbondingInfo(operator)[0].amount, 10 ether);
        vm.stopPrank();
    }

    function test_slash_queueOrderAcrossMaturity() public {
        _activatePosa();
        vm.startPrank(operator);
        stakeHub.stake{value: 100 ether}();
        stakeHub.unstake(40 ether);
        vm.stopPrank();
        vm.prank(admin);
        stakeHub.setUnbondingPeriod(1 days);
        vm.prank(operator);
        stakeHub.unstake(30 ether);
        IDelegationPool.UnbondingInfo[] memory requests = stakeHub.getUnbondingInfo(operator);
        assertGt(requests[0].unbondTime, requests[1].unbondTime);
        vm.warp(requests[1].unbondTime);
        vm.expectRevert(DelegationPool.UnbondingCompleted.selector);
        vm.prank(operator);
        stakeHub.cancelUnstake(1, 30 ether, requests[1].unbondTime);
        vm.prank(STAKE_HUB_ADDR);
        assertEq(delegationPool.slash(operator, 85 ether), 85 ether);
        assertEq(protocolReserve.slashedBalance(), 85 ether);
        assertEq(stakeHub.getUnbondingInfo(operator).length, 1);
        assertEq(stakeHub.getUnbondingInfo(operator)[0].amount, 15 ether);
        assertEq(stakeHub.getUnbondingInfo(operator)[0].unbondTime, requests[1].unbondTime);
        vm.prank(operator);
        assertEq(stakeHub.claimUnstake(), 15 ether);
        assertEq(address(delegationPool).balance, 0);
    }

    function test_sweepUndistributedRewards_indexRemainder() public {
        _activatePosa();
        deal(STAKE_HUB_ADDR, 3 ether);
        vm.prank(STAKE_HUB_ADDR);
        delegationPool.deposit{value: 3 ether}(operator);
        vm.prank(REWARD_HUB_ADDR);
        delegationPool.distributeReward{value: 10}(0, 0, address(0));
        assertEq(delegationPool.rewardPerStake(), 3);
        assertEq(delegationPool.earned(operator), 9);
        assertEq(delegationPool.undistributedRewards(), 1);
        vm.prank(admin);
        delegationPool.sweepUndistributedRewards();
        assertEq(delegationPool.undistributedRewards(), 0);
        assertEq(protocolReserve.unpaidRewardBalance(), 1);
        assertEq(address(delegationPool).balance, 3 ether + 9);
    }

    function test_transferStake_validatorAfterRevocation() public {
        uint256 minimum = stakeHub.minValidatorStake();
        _register(operator, validatorAddr, 0x01, "node01", minimum);
        _register(operator2, validatorAddr2, 0x02, "node02", minimum);
        _register(operator3, validatorAddr3, 0x03, "node03", minimum);
        vm.clearMockedCalls();
        vm.etch(VALIDATOR_SET_ADDR, address(new ValidatorSet()).code);
        (address[] memory validators, bytes[] memory signers,,,) = stakeHub.getValidators(0, 0);
        vm.prank(block.coinbase);
        ValidatorSet(VALIDATOR_SET_ADDR).initialize(admin, validators, signers);
        _activatePosa();

        vm.prank(REWARD_HUB_ADDR);
        delegationPool.distributeReward(30 ether, 0, address(0));
        assertEq(stakeHub.getEarnedReward(operator), 10 ether);
        vm.prank(operator);
        stakeHub.unstake(100 ether);
        assertFalse(stakeHub.isEligibleValidator(validatorAddr));
        IDelegationPool.UnbondingInfo memory request = stakeHub.getUnbondingInfo(operator)[0];
        assertEq(request.amount, 100.001 ether);
        vm.prank(operator);
        stakeHub.cancelUnstake(0, request.amount, request.unbondTime);
        assertEq(stakeHub.getStakedAmount(operator), minimum + 0.001 ether);
        assertTrue(stakeHub.isEligibleValidator(validatorAddr));
        (,, uint256[] memory powers,,) = stakeHub.getValidators(0, 1);
        assertEq(powers[0], 0);
        vm.prank(operator);
        stakeHub.unjail();
        (,, powers,,) = stakeHub.getValidators(0, 1);
        assertEq(powers[0], minimum + 0.001 ether);

        vm.prank(operator);
        stakeHub.revokeValidator();
        vm.prank(admin);
        delegationPool.setStakeTransferor(delegator);
        vm.expectRevert(abi.encodeWithSelector(DelegationPool.OperatorStakeTransfer.selector, operator));
        vm.prank(delegator);
        delegationPool.transferStake(operator, delegator, type(uint256).max);
        vm.prank(admin);
        delegationPool.setStakeTransferor(address(0));
        vm.prank(admin);
        stakeHub.setStakeTransferAccount(delegator);
        vm.prank(operator);
        assertEq(stakeHub.transferStake(delegator, type(uint256).max), 9.999 ether);
        assertEq(stakeHub.getStakedAmount(delegator), minimum + 10 ether);
    }

    function test_compoundFor_fullCommission() public {
        _activatePosa();
        vm.prank(operator);
        stakeHub.stake{value: 10 ether}();
        vm.prank(REWARD_HUB_ADDR);
        delegationPool.distributeReward(1 ether, 0, address(0));
        vm.prank(admin);
        delegationPool.setCompounder(delegator);
        vm.prank(delegator);
        assertEq(delegationPool.compoundFor(operator, operator, 1 ether, operator2), 1 ether);
        assertEq(stakeHub.getStakedAmount(operator), 10 ether);
        assertEq(stakeHub.getEarnedReward(operator), 0);
        assertEq(stakeHub.getStakedAmount(operator2), 1 ether);
        assertEq(stakeHub.getEarnedReward(operator2), 0);
        assertEq(stakeHub.getTotalStaked(), 11 ether);
    }

    function test_distributeReward_fractionAcrossUpdates() public {
        _activatePosa();
        deal(STAKE_HUB_ADDR, 1.5 ether);
        vm.prank(STAKE_HUB_ADDR);
        delegationPool.deposit{value: 1.5 ether}(operator);

        vm.startPrank(REWARD_HUB_ADDR);
        delegationPool.distributeReward{value: 2}(0, 0, address(0));
        assertEq(delegationPool.earned(operator), 1);
        assertEq(delegationPool.undistributedRewards(), 0);
        delegationPool.distributeReward{value: 2}(0, 0, address(0));
        vm.stopPrank();
        assertEq(delegationPool.rewardPerStake(), 2);
        assertEq(delegationPool.earned(operator), 3);
        assertEq(delegationPool.undistributedRewards(), 0);
    }

    function _register(address account, address validator, bytes1 seed, string memory id, uint256 amount) private {
        bytes memory signer = new bytes(48);
        signer[0] = seed;
        bytes memory authorization = signValidatorAuthorization(stakeHub, account, validator);
        vm.prank(account);
        stakeHub.applyValidator{value: amount}(validator, authorization, signer, new bytes(96), id);
    }
}
